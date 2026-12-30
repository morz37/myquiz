// Static export needs at least one param for the dynamic segment. The Go
// server serves this placeholder shell for any /rooms/<code>[...] and the
// client reads the real code from the URL.
export function generateStaticParams() {
  return [{ code: "_" }];
}

export default function Layout({ children }: { children: React.ReactNode }) {
  return <>{children}</>;
}
