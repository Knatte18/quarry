/** Declarations that merge, and two that collide. */

export class Widget {
  size = 0;
  render(): void {}
}
export interface Widget {
  size: number;
  label: string;
}

export interface Config {
  name: string;
}
export namespace Config {
  export const defaults = {};
}

export interface Panel {
  width: number;
}
export interface Panel {
  width: number;
}

export function twice(): void {}
export function twice(): void {}

export class Duplicate {}
export class Duplicate {}

export class Registry {
  lookup<T extends object>(key: string, fallback?: T): T | undefined {
    return fallback;
  }
}

export type Post = { id: number };
export function Post(): void {}

export type Both = string;
export interface Both {}
export function Both(): void {}

export const first = 1; /** Trails first. */
export const second = 2;

export abstract class Factory {
  static create(): void {}
  create(): void {}
  build(): void {}
  build(): void {}
  static count = 0;
  static count = 1;
  static accessor made = 0;
  protected abstract accessor /* the display label */ label: string;
}

export declare class Gadget {
  size: number;
}
export declare function Gadget(): Gadget;

/** Sums two numbers. */
// Plain remark.
// eslint-disable-next-line
export function sum(a: number, b: number): number {
  return a + b;
}
