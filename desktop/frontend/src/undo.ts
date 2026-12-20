export function UndoStatus(id: string): Promise<unknown> {
  return window.go.main.App.UndoStatus(id);
}
