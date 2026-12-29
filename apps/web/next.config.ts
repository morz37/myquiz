import type { NextConfig } from "next";
import path from "node:path";
import { fileURLToPath } from "node:url";

const repoRoot = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  "..",
  "..",
);

const nextConfig: NextConfig = {
  cacheComponents: true,
  partialPrefetching: true,
  turbopack: {
    root: repoRoot,
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
  async rewrites() {
    return [
      { source: "/api/:path*", destination: "http://localhost:8080/api/:path*" },
      { source: "/r/:code/info", destination: "http://localhost:8080/r/:code/info" },
      { source: "/r/:code/join", destination: "http://localhost:8080/r/:code/join" },
      { source: "/r/:code/me", destination: "http://localhost:8080/r/:code/me" },
      { source: "/r/:code/avatar", destination: "http://localhost:8080/r/:code/avatar" },
      { source: "/r/:code/ws", destination: "http://localhost:8080/r/:code/ws" },
    ];
  },
};

export default nextConfig;
