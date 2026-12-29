async function renderMermaidBlocks() {
  const blocks = document.querySelectorAll("pre > code.language-mermaid");
  if (blocks.length === 0) {
    return;
  }

  // Keep the source visible if the renderer cannot load.
  const { default: mermaid } = await import(
    "https://cdn.jsdelivr.net/npm/mermaid@11.12.2/dist/mermaid.esm.min.mjs"
  );
  mermaid.initialize({
    startOnLoad: false,
    securityLevel: "strict",
    theme: "dark",
  });

  blocks.forEach((code) => {
    const diagram = document.createElement("pre");
    diagram.className = "mermaid";
    diagram.textContent = code.textContent;
    const wrapper = code.closest(".highlighter-rouge") || code.parentElement;
    wrapper.replaceWith(diagram);
  });

  await mermaid.run({ querySelector: ".mermaid" });
}

if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", renderMermaidBlocks, { once: true });
} else {
  renderMermaidBlocks();
}
