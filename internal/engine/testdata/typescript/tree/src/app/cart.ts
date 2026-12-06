/**
 * Shopping cart model.
 *
 * Holds lines and totals.
 */

import { log } from "./log";

@sealed
export class Cart {
  /** The lines in the cart. */
  items: Item[] = [];
  static readonly limit: number = 10;
  #secret = 1;
  [Symbol.iterator]() {}
  "quoted"() {}
  42() {}

  constructor(private readonly owner: string) {
    const local = 1;
  }

  @logged
  @traced()
  add(item: Item): void {
    function inner() {}
  }

  get size(): number {
    return this.items.length;
  }

  set size(value: number) {}

  remove(id: string): void;
  remove(item: Item): void;
  remove(target: unknown): void {}

  *lines() {}

  async delete(): Promise<void> {}

  static {
    const hidden = 1;
  }
}

/** A shape with an area. */
export abstract class Shape {
  abstract area(): number;
  abstract readonly sides: number;
  describe(): string {
    return "shape";
  }
}

export interface Item {
  id: string;
  price: number;
  total(quantity: number): number;
  get label(): string;
  (call: string): void;
  new (raw: string): Item;
  [key: string]: unknown;
  "quoted-key": string;
}

export type Money = { amount: number; currency: string };

export enum Color {
  Red,
  Green = "green",
  "Blue Sky" = 3,
}

const enum Direction { Up = 1, Down }

export function total(items: Item[]): number {
  const sum = 0;
  return sum;
}

function* ids() {}

export async function checkout(
  cart: Cart,
): Promise<boolean> {
  return true;
}

export function parse(text: string): Item;
export function parse(raw: unknown): Item;
export function parse(input: unknown): Item {
  return input as Item;
}

declare function boot(): void;

export const format = (money: Money): string => `${money.amount} ${money.currency}`;

export const render = function (cart: Cart): string {
  return "";
};

export const TAX = 0.25,
  discount = (price: number) => price * 0.9,
  label: string = "cart";
let counter = 0;
var legacy;

const { a, b } = { a: 1, b: 2 };
const [first] = [1];
const shopper = { name: "x", greet() {} };
const Anonymous = class { method() {} };

if (TAX > 0) {
  function hidden() {}
  const inIf = 1;
}

{
  const inBlock = 1;
}

try {
  class InTry {}
} catch {}

export default class Store {
  static #instances = 0;
}
