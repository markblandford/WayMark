// "/" focuses the search box, unless the user is typing in a field.
document.addEventListener("keydown", (e) => {
  if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey) return;
  const t = e.target;
  if (t instanceof HTMLElement && (t.isContentEditable || t.closest("input, textarea, select"))) return;
  const box = document.getElementById("search");
  if (!box) return;
  e.preventDefault();
  box.focus();
  box.select();
});
