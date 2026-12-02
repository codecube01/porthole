function FindProxyForURL(url, host) {
  host = host.toLowerCase();
  // always direct: local names and private addresses
  if (isPlainHostName(host) || host === "localhost" || dnsDomainIs(host, ".local") ||
      /^127\./.test(host) || /^10\./.test(host) || /^192\.168\./.test(host) ||
      /^172\.(1[6-9]|2\d|3[01])\./.test(host) || host === "::1" || host === "[::1]") return "DIRECT";
  return "DIRECT";
}
