// SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/grafvonb/c8volt/cmd"
	"github.com/spf13/cobra"
	"github.com/spf13/cobra/doc"
)

// main generates CLI documentation in the specified format and output directory.
// https://cobra.dev/docs/how-to-guides/clis-for-llms/
func main() {
	out := flag.String("out", "./docs/cli", "output directory")
	format := flag.String("format", "markdown", "markdown|man|rest")
	front := flag.Bool("frontmatter", false, "prepend simple YAML front matter to markdown")
	flag.Parse()

	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}

	root := cmd.Root()
	root.DisableAutoGenTag = true // stable, reproducible files (no timestamp footer)

	switch *format {
	case "markdown":
		if *front {
			prep := func(filename string) string {
				base := filepath.Base(filename)
				name := strings.TrimSuffix(base, filepath.Ext(base))
				title := strings.ReplaceAll(name, "_", " ")
				return fmt.Sprintf("---\ntitle: %q\nslug: %q\ndescription: \"CLI reference for %s\"\n---\n\n", title, name, title)
			}
			link := func(name string) string { return docsReferenceLinkName(name) }
			if err := doc.GenMarkdownTreeCustom(root, *out, prep, link); err != nil {
				log.Fatal(err)
			}
		} else {
			prep := func(filename string) string {
				base := filepath.Base(filename)
				name := strings.TrimSuffix(base, filepath.Ext(base))
				return cliMarkdownPrelude(name)
			}
			link := func(name string) string { return docsReferenceLinkName(name) }
			if err := doc.GenMarkdownTreeCustom(root, *out, prep, link); err != nil {
				log.Fatal(err)
			}
			if err := removeStaleCLIReferencePages(root, *out); err != nil {
				log.Fatal(err)
			}
			if err := syncCLICommandTree(root, filepath.Join(*out, "command-tree.md")); err != nil {
				log.Fatal(err)
			}
			if err := syncDocsIndexFromReadme("README.md", "./docs/index.md"); err != nil {
				log.Fatal(err)
			}
		}
	case "man":
		hdr := &doc.GenManHeader{Title: strings.ToUpper(root.Name()), Section: "1"}
		if err := doc.GenManTree(root, hdr, *out); err != nil {
			log.Fatal(err)
		}
	case "rest":
		if err := doc.GenReSTTree(root, *out); err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatalf("unknown format: %s", *format)
	}
}

func cliMarkdownPrelude(name string) string {
	title := strings.ReplaceAll(name, "_", " ")
	if name == "c8volt" {
		return fmt.Sprintf(`---
title: %q
permalink: /cli/c8volt/
parent: "CLI Reference"
nav_order: 1
nav_exclude: false
---

`, title)
	}

	prelude := fmt.Sprintf("---\ntitle: %q\nnav_exclude: true\n---\n\n", title)
	if strings.HasPrefix(name, "c8volt_ops") {
		return prelude
	}
	return prelude + "[CLI Reference]({{ \"/cli/\" | relative_url }})\n"
}

// syncCLICommandTree writes the command index from the registered public command tree.
func syncCLICommandTree(root *cobra.Command, dst string) error {
	body := strings.Builder{}
	body.WriteString(`---
title: "Command Tree"
permalink: /cli/command-tree/
parent: "CLI Reference"
nav_order: 3
nav_exclude: false
has_toc: true
---

# CLI Command Tree

This generated tree lists the root reference plus the 62 available c8volt commands. Each entry links to the generated reference page for the same command metadata used by the binary.

`)
	body.WriteString(commandTreeMarkdown(root, 0))

	if err := os.WriteFile(dst, []byte(body.String()), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	return nil
}

func commandTreeMarkdown(command *cobra.Command, depth int) string {
	if depth > 0 && !command.IsAvailableCommand() {
		return ""
	}

	indent := strings.Repeat("  ", depth)
	line := fmt.Sprintf("%s- [`%s`](%s)", indent, command.CommandPath(), commandReferenceLink(command))
	if command.Short != "" {
		line += " - " + command.Short
	}
	line += "\n"

	children := strings.Builder{}
	for _, child := range command.Commands() {
		children.WriteString(commandTreeMarkdown(child, depth+1))
	}

	return line + children.String()
}

func commandReferenceName(command *cobra.Command) string {
	return docsLinkName(strings.ReplaceAll(command.CommandPath(), " ", "_") + ".md")
}

// removeStaleCLIReferencePages removes command pages from earlier command trees.
// The c8volt*.md namespace in the CLI directory is reserved for generated pages.
func removeStaleCLIReferencePages(root *cobra.Command, out string) error {
	expected := make(map[string]struct{})
	var collect func(*cobra.Command)
	collect = func(command *cobra.Command) {
		if command != root && !command.IsAvailableCommand() {
			return
		}
		expected[commandReferenceName(command)+".md"] = struct{}{}
		for _, child := range command.Commands() {
			collect(child)
		}
	}
	collect(root)

	files, err := filepath.Glob(filepath.Join(out, "c8volt*.md"))
	if err != nil {
		return fmt.Errorf("list generated CLI pages: %w", err)
	}
	for _, path := range files {
		name := filepath.Base(path)
		if name != "c8volt.md" && !strings.HasPrefix(name, "c8volt_") {
			continue
		}
		if _, ok := expected[name]; ok {
			continue
		}
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("remove stale CLI page %s: %w", path, err)
		}
	}
	return nil
}

func commandReferenceLink(command *cobra.Command) string {
	return docsReferenceLink(commandReferenceName(command))
}

func docsReferenceLinkName(name string) string {
	return docsReferenceLink(docsLinkName(name))
}

func docsReferenceLink(name string) string {
	if name == "c8volt" {
		return `{{ "/cli/c8volt/" | relative_url }}`
	}
	return fmt.Sprintf(`{{ "/cli/%s" | relative_url }}`, name)
}

func syncDocsIndexFromReadme(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("read %s: %w", src, err)
	}

	body := string(b)
	body = stripDocsIndexExcludedBlocks(body)
	body = rewriteDocsIndexLinks(body)

	const frontMatter = `---
title: "c8volt"
permalink: /
nav_order: 1
nav_exclude: true
has_toc: true
---

`

	buildInfo := formatDocsBuildInfo(cmd.CurrentBuildInfo())

	if err := os.WriteFile(dst, []byte(frontMatter+buildInfo+body), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}
	return nil
}

// stripDocsIndexExcludedBlocks removes README-only content before generating the docs homepage.
func stripDocsIndexExcludedBlocks(body string) string {
	return docsIndexExcludePattern.ReplaceAllString(body, "")
}

// rewriteDocsIndexLinks converts README-relative links into links valid from the generated docs index.
func rewriteDocsIndexLinks(body string) string {
	body = strings.ReplaceAll(body, "./docs/logo/", "./logo/")
	body = strings.ReplaceAll(body, "./docs/assets/", "./assets/")
	body = strings.ReplaceAll(body, "](docs/assets/", "](./assets/")
	body = strings.ReplaceAll(body, "](./docs/cli/index.md)", "](./cli/)")
	body = strings.ReplaceAll(body, "](docs/ops/index.md)", "](./ops/)")
	body = strings.ReplaceAll(body, "](./docs/ops/index.md)", "](./ops/)")
	body = cliReferenceLinkTargetPattern.ReplaceAllString(body, "](./cli/$2)")
	body = hostedCLIReferenceLinkTargetPattern.ReplaceAllStringFunc(body, func(linkTarget string) string {
		matches := hostedCLIReferenceLinkTargetPattern.FindStringSubmatch(linkTarget)
		if len(matches) != 2 {
			return linkTarget
		}
		if matches[1] == "command-tree" || matches[1] == "c8volt" {
			return "](./cli/" + matches[1] + "/)"
		}
		return "](./cli/" + matches[1] + ")"
	})
	body = opsPlaybookLinkTargetPattern.ReplaceAllString(body, "](./ops/$2/)")

	body = rewriteGovernanceLinks(body)

	return body
}

var (
	docsIndexExcludePattern             = regexp.MustCompile(`(?s)<!--\s*docs-index-exclude-start\s*-->.*?<!--\s*docs-index-exclude-end\s*-->\s*`)
	cliReferenceLinkTargetPattern       = regexp.MustCompile(`\]\((\./)?docs/cli/([A-Za-z0-9_.-]+)\.md\)`)
	hostedCLIReferenceLinkTargetPattern = regexp.MustCompile(`\]\(https://c8volt\.info/cli/(c8volt[A-Za-z0-9_.-]*|command-tree)/?\)`)
	opsPlaybookLinkTargetPattern        = regexp.MustCompile(`\]\((\./)?docs/ops/([A-Za-z0-9_.-]+)\.md\)`)
	governanceLinkTargetPattern         = regexp.MustCompile(`\]\((\./)?([A-Za-z0-9_.-]+)\)`)
	governanceDocs                      = map[string]string{
		"code_of_conduct.md": "CODE_OF_CONDUCT.md",
		"contributing.md":    "CONTRIBUTING.md",
		"copyright":          "COPYRIGHT",
		"license":            "LICENSE",
		"notice.md":          "NOTICE.md",
		"security.md":        "SECURITY.md",
		"trademarks.md":      "TRADEMARKS.md",
	}
)

// rewriteGovernanceLinks points governance documents at their canonical repository URLs.
func rewriteGovernanceLinks(body string) string {
	return governanceLinkTargetPattern.ReplaceAllStringFunc(body, func(linkTarget string) string {
		matches := governanceLinkTargetPattern.FindStringSubmatch(linkTarget)
		if len(matches) != 3 {
			return linkTarget
		}

		doc, ok := governanceDocs[strings.ToLower(matches[2])]
		if !ok {
			return linkTarget
		}

		return "](https://github.com/grafvonb/c8volt/blob/main/" + doc + ")"
	})
}

func docsLinkName(name string) string {
	lower := strings.ToLower(name)
	return strings.TrimSuffix(lower, filepath.Ext(lower))
}

// formatDocsBuildInfo renders release/build provenance plus compatibility disclosure for generated docs.
func formatDocsBuildInfo(info cmd.BuildInfo) string {
	if isTaggedReleaseVersion(info.Version) {
		return fmt.Sprintf("> Generated from release `%s`, commit `%s`, built `%s` | Supported Camunda 8 versions: %s\n\n", info.Version, info.Commit, info.Date, info.SupportedCamundaVersions)
	}

	return fmt.Sprintf("> Generated from build `c8volt %s`, commit `%s`, built `%s` | Supported Camunda 8 versions: %s\n\n", info.Version, info.Commit, info.Date, info.SupportedCamundaVersions)
}

func isTaggedReleaseVersion(version string) bool {
	return strings.HasPrefix(version, "v") && !strings.Contains(version, "-") && version != "dev"
}
