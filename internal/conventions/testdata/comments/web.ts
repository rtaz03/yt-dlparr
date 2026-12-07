/// <reference types="vite/client" />
// biome-ignore lint/style/noNonNullAssertion: the fixture needs one
const a = b!;
// a TypeScript comment the check must catch
const url = "http://example.com//x";
const re = /\/\/[/]/;
const half = a / 2; /* a block comment the check must catch */
const t = `x ${a /* caught in a template */} // not a comment`;
const text = 'it\'s // still a string';
const jsx = <p>it's fine</p>; // caught after an apostrophe
