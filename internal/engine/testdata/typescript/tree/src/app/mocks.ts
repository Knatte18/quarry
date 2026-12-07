declare function importOriginal<T>(): Promise<T>;

vi.mock("./cart", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./cart")>();
  return { ...actual };
});

vi.mock("./shapes", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./shapes")>()),
}));

export async function loadCart() {
  return importOriginal<import("./cart").Cart>();
}

export class Loader {
  async load() {
    return importOriginal<typeof import("./cart")>();
  }
}

export const loaded = 1;
