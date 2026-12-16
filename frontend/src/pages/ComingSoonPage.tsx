import { Link } from 'react-router-dom';

interface ComingSoonPageProps {
  title: string;
  phase: string;
  description: string;
}

export function ComingSoonPage({ title, phase, description }: ComingSoonPageProps) {
  return (
    <div className="rounded-2xl border border-slate-800 bg-slate-900/60 p-6 text-center">
      <span className="inline-block rounded-full bg-emerald-500/15 px-3 py-1 text-xs font-medium text-emerald-300">
        {phase}
      </span>
      <h1 className="mt-3 text-xl font-semibold text-white">{title}</h1>
      <p className="mx-auto mt-2 max-w-md text-sm text-slate-400">{description}</p>
      <Link
        to="/settings"
        className="mt-5 inline-flex min-h-[42px] items-center rounded-xl bg-slate-800 px-4 text-sm font-medium text-slate-100 hover:bg-slate-700"
      >
        Anar a Ajustos
      </Link>
    </div>
  );
}
