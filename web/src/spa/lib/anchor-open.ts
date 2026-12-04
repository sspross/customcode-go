export function installAnchorOpen(win: Window = window): void {
  win.open = (url?: string | URL): Window | null => {
    if (url === undefined || url === "") return null;
    const anchor = win.document.createElement("a");
    anchor.href = String(url);
    anchor.target = "_blank";
    anchor.rel = "noopener noreferrer";
    win.document.body.append(anchor);
    anchor.click();
    anchor.remove();
    return null;
  };
}
