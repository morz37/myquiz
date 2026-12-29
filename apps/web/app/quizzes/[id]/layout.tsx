// Static export needs at least one param for the dynamic segment. The Go
// server serves this placeholder shell for any /quizzes/<id> and the client
// reads the real id from the URL.
export function generateStaticParams() {
  return [{ id: "_" }];
}

export default function Layout({ children }: { children: React.ReactNode }) {
  return <>{children}</>;
}
