/// <reference types="node" />

declare const VERSION: string;
declare function boot(mode: string): void;
declare namespace App {
  interface Config {
    debug: boolean;
  }
}
interface Env {
  NODE_ENV: string;
}
declare module "virtual:config" {
  export const config: Env;
}
declare global {
  interface Window {
    app: unknown;
  }
}
declare module Plugins {
  export function load(): void;
}
