export {};

declare global {
  interface Window {
    go: { main: { App: Record<string, (...args: any[]) => Promise<any>> } };
  }
}
