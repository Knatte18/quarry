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
