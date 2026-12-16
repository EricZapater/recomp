import { useState, type FormEvent } from 'react';
import { useAuthStore } from '../store/authStore';

export function SetupPage() {
  const setupMaster = useAuthStore((s) => s.setupMaster);
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [importMeals, setImportMeals] = useState(false);
  const [importCarbs, setImportCarbs] = useState(false);
  const [importWorkouts, setImportWorkouts] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await setupMaster({
        name: name.trim(),
        email: email.trim(),
        password,
        import_defaults: {
          meals: importMeals,
          carbs: importCarbs,
          workouts: importWorkouts,
        },
      });
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error creant el compte master');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="flex min-h-dvh items-center justify-center bg-slate-950 px-4 py-10">
      <div className="w-full max-w-md rounded-2xl border border-slate-800 bg-slate-900/70 p-6 shadow-xl">
        <div className="mb-6 flex items-center gap-3">
          <img src="/icon.svg" alt="" className="h-10 w-10 rounded-xl" />
          <div>
            <h1 className="text-xl font-semibold text-white">Configuració inicial</h1>
            <p className="text-sm text-slate-400">Crea el compte administrador (master)</p>
          </div>
        </div>

        {error && (
          <div role="alert" className="mb-4 rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">
            {error}
          </div>
        )}

        <form onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label htmlFor="setup-name" className="mb-1.5 block text-sm font-medium text-slate-200">
              Nom
            </label>
            <input
              id="setup-name"
              type="text"
              required
              autoComplete="name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Eric"
              className="min-h-[44px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 text-sm text-white placeholder:text-slate-500 focus:border-emerald-500 focus:outline-none"
            />
          </div>

          <div>
            <label htmlFor="setup-email" className="mb-1.5 block text-sm font-medium text-slate-200">
              Correu electrònic
            </label>
            <input
              id="setup-email"
              type="email"
              required
              autoComplete="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="tu@exemple.cat"
              className="min-h-[44px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 text-sm text-white placeholder:text-slate-500 focus:border-emerald-500 focus:outline-none"
            />
          </div>

          <div>
            <label htmlFor="setup-password" className="mb-1.5 block text-sm font-medium text-slate-200">
              Contrasenya (mínim 8 caràcters)
            </label>
            <input
              id="setup-password"
              type="password"
              required
              minLength={8}
              autoComplete="new-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="min-h-[44px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3.5 text-sm text-white focus:border-emerald-500 focus:outline-none"
            />
          </div>

          <fieldset className="rounded-xl border border-slate-800 bg-slate-950/60 p-3.5">
            <legend className="px-1 text-xs font-medium uppercase tracking-wider text-slate-400">
              Dades base opcionals (buit per defecte)
            </legend>
            <div className="mt-1 space-y-2.5 text-sm text-slate-300">
              <label className="flex min-h-[36px] cursor-pointer items-center gap-2.5">
                <input
                  type="checkbox"
                  checked={importMeals}
                  onChange={(e) => setImportMeals(e.target.checked)}
                  className="h-4 w-4 rounded border-slate-600 accent-emerald-500"
                />
                <span>Importar plantilles d&apos;àpats</span>
              </label>
              <label className="flex min-h-[36px] cursor-pointer items-center gap-2.5">
                <input
                  type="checkbox"
                  checked={importCarbs}
                  onChange={(e) => setImportCarbs(e.target.checked)}
                  className="h-4 w-4 rounded border-slate-600 accent-emerald-500"
                />
                <span>Importar equivalències de carbohidrats</span>
              </label>
              <label className="flex min-h-[36px] cursor-pointer items-center gap-2.5">
                <input
                  type="checkbox"
                  checked={importWorkouts}
                  onChange={(e) => setImportWorkouts(e.target.checked)}
                  className="h-4 w-4 rounded border-slate-600 accent-emerald-500"
                />
                <span>Importar rutina d&apos;entrenament base</span>
              </label>
            </div>
          </fieldset>

          <button
            type="submit"
            disabled={submitting}
            className="min-h-[46px] w-full rounded-xl bg-emerald-500 px-4 py-2.5 text-sm font-semibold text-slate-950 transition hover:bg-emerald-400 disabled:opacity-50"
          >
            {submitting ? 'Inicialitzant...' : 'Crear compte master'}
          </button>
        </form>
      </div>
    </div>
  );
}
