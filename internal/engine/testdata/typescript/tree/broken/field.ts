export class Holder {
  value = importOriginal<typeof import("./a")>();
}
