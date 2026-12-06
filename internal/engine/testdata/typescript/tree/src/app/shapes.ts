/** Geometry namespaces and the declarations that merge. */

export namespace Shapes {
  export class Circle {
    area(): number {
      return 0;
    }
  }
  const PI = 3.14;
  namespace Inner {
    export function helper() {}
  }
  function local() {
    const nested = 1;
  }
}

namespace Shapes {
  export interface Options {
    radius: number;
  }
}

module Legacy {
  export var version = 1;
}

namespace Geo.Units {
  export const Meter = 1;
}

namespace Geo {
  export const Origin = 0;
}

export class Album {
  title = "";
}
export namespace Album {
  export const Kind = "album";
}

export function build(): void {}
export namespace build {
  export const version = "1";
}

export enum Level { Low }
export enum Level { High = 2 }

export interface Point { x: number }
export interface Point { y: number }

export type Pair = [number, number];
export const Pair = (a: number, b: number): Pair => [a, b];
