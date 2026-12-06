#!/usr/bin/env node
// @ts-nocheck
/**
 * The command-line entry point.
 *
 * Parses arguments and runs.
 */

const value: unknown = 1;
export const size = <number>value;
export const twice = <T>(x: T): T[] => [x, x];
