// Runs the golden PAC files as JavaScript, the way a browser or the macOS
// proxy fetcher does, and checks where hosts go. The Go tests only compare
// text; this pins behaviour. Run with `make pac-test`.
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

// Chrome's definitions of the two PAC helpers the file uses.
const isPlainHostName = (h) => !h.includes(".");
const dnsDomainIs = (h, d) => h.length >= d.length && h.slice(-d.length) === d;

function load(name) {
  const src = readFileSync(new URL(`./testdata/${name}.golden.pac`, import.meta.url), "utf8");
  const fn = new Function("isPlainHostName", "dnsDomainIs", `${src}\nreturn FindProxyForURL;`)(isPlainHostName, dnsDomainIs);
  return (host) => fn(`https://${host}/`, host);
}

const A = "PROXY 127.0.0.1:1081";
const B = "PROXY 127.0.0.1:1082";

test("a more specific binding wins, subdomains follow, other names don't", () => {
  const route = load("overlap");
  assert.equal(route("api.example.com"), B);
  assert.equal(route("x.api.example.com"), B);
  assert.equal(route("API.Example.COM"), B);
  assert.equal(route("example.com"), A);
  assert.equal(route("www.example.com"), A);
  assert.equal(route("notexample.com"), "DIRECT");
});

test("a trailing dot does not skip the rule", () => {
  const route = load("overlap");
  assert.equal(route("example.com."), A);
  assert.equal(route("api.example.com."), B);
});

test("names that only look like private addresses are still bound", () => {
  const route = load("overlap");
  assert.equal(route("10.example.com"), A);
  assert.equal(route("172.16.example.com"), A);
  assert.equal(route("192.168.1.5.example.com"), A);
});

test("local names and private addresses go direct even when other sites use a tunnel", () => {
  const route = load("tunnel_default");
  for (const h of [
    "localhost", "printer", "nas.local", "127.0.0.1", "10.1.2.3", "172.16.0.1", "172.31.255.255",
    "192.168.1.5", "169.254.169.254", "::1", "[::1]", "fd00::1", "[fd12:3456::1]", "fe80::1", "[fe80::1]",
  ]) {
    assert.equal(route(h), "DIRECT", h);
  }
  assert.equal(route("172.32.0.1"), B); // not private
  assert.equal(route("203.0.113.9"), B);
  assert.equal(route("192.168.1.5.nip.example"), B); // a name, not an address
});

test("porthole's own node servers and subscription hosts go direct (no loop through Docker Desktop)", () => {
  const route = load("servers_direct");
  assert.equal(route("node.example.net"), "DIRECT");
  assert.equal(route("NODE.example.net"), "DIRECT");
  assert.equal(route("203.0.113.7"), "DIRECT");
  assert.equal(route("cached.example.net"), "DIRECT");
  assert.equal(route("sub.example.org"), "DIRECT");
  // even when a site rule covers them
  assert.equal(route("bound.example.net"), "DIRECT");
  assert.equal(route("www.example.net"), A);
  // only the exact host: other names under it follow the rules
  assert.equal(route("x.node.example.net"), A);
  assert.equal(route("other.example.org"), B);
});

test("node TLS names and transport hosts go direct too (Docker Desktop routes by SNI, e.g. Reality)", () => {
  const route = load("servers_direct");
  for (const h of ["sni.example.com", "cdn.example.com", "ws.example.com", "h2a.example.com", "h2b.example.com", "hu.example.com", "203.0.113.8"]) {
    assert.equal(route(h), "DIRECT", h);
  }
  assert.equal(route("www.example.com"), "PROXY 127.0.0.1:1082");
});
