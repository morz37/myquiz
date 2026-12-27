import Link from "next/link";

const buttonBase =
  "rounded-2xl px-5 py-3 text-center font-semibold transition focus:outline-none focus-visible:ring-2 focus-visible:ring-indigo-400/70";

export default function HomePage() {
  return (
    <main className="flex flex-1 items-center justify-center p-6">
      <div className="glass w-full max-w-md p-8 text-center">
        <h1 className="accent-text text-4xl font-extrabold tracking-tight">
          myquiz
        </h1>
        <p className="mt-3 text-sm text-white/60">
          Онлайн-квиз в реальном времени. Создавайте, запускайте и играйте с
          друзьями.
        </p>
        <div className="mt-8 flex flex-col gap-3">
          <Link href="/login" className={`${buttonBase} accent-solid text-white`}>
            Войти
          </Link>
          <Link
            href="/register"
            className={`${buttonBase} border border-white/15 text-white/90 hover:bg-white/5`}
          >
            Создать аккаунт
          </Link>
        </div>
      </div>
    </main>
  );
}
