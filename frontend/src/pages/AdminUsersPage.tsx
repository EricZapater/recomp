import { useEffect, useRef, useState, type FormEvent } from 'react';
import { KeyRound, Trash2, UserPlus } from 'lucide-react';
import {
  createUser,
  deleteUser,
  listUsers,
  resetUserPassword,
  updateUser,
} from '../api/admin';
import { useAuthStore } from '../store/authStore';
import type { User, UserRole } from '../types/api';

export function AdminUsersPage() {
  const currentUser = useAuthStore((s) => s.user);
  const [users, setUsers] = useState<User[]>([]);
  const [loading, setLoading] = useState(true);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  // Create form (empty defaults by default)
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState<UserRole>('user');
  const [impMeals, setImpMeals] = useState(false);
  const [impCarbs, setImpCarbs] = useState(false);
  const [impWorkouts, setImpWorkouts] = useState(false);
  const [creating, setCreating] = useState(false);

  // Reset password dialog
  const dialogRef = useRef<HTMLDialogElement | null>(null);
  const [resetTarget, setResetTarget] = useState<User | null>(null);
  const [resetPasswordVal, setResetPasswordVal] = useState('');
  const [resetting, setResetting] = useState(false);

  const load = async () => {
    setLoading(true);
    try {
      const list = await listUsers();
      setUsers(list);
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error carregant usuaris' });
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
  }, []);

  const handleCreate = async (e: FormEvent) => {
    e.preventDefault();
    setCreating(true);
    setFeedback(null);
    try {
      const created = await createUser({
        name: name.trim(),
        email: email.trim(),
        password,
        role,
        import_defaults: {
          meals: impMeals,
          carbs: impCarbs,
          workouts: impWorkouts,
        },
      });
      setUsers((prev) => [...prev, created]);
      setName('');
      setEmail('');
      setPassword('');
      setRole('user');
      setImpMeals(false);
      setImpCarbs(false);
      setImpWorkouts(false);
      setFeedback({ type: 'ok', text: `Usuari ${created.name} creat.` });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error creant usuari' });
    } finally {
      setCreating(false);
    }
  };

  const handleToggleActive = async (target: User) => {
    setFeedback(null);
    try {
      const updated = await updateUser(target.id, {
        name: target.name,
        role: target.role,
        is_active: !target.is_active,
      });
      setUsers((prev) => prev.map((u) => (u.id === target.id ? updated : u)));
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error actualitzant usuari' });
    }
  };

  const handleToggleRole = async (target: User) => {
    setFeedback(null);
    try {
      const nextRole: UserRole = target.role === 'master' ? 'user' : 'master';
      const updated = await updateUser(target.id, {
        name: target.name,
        role: nextRole,
        is_active: target.is_active,
      });
      setUsers((prev) => prev.map((u) => (u.id === target.id ? updated : u)));
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error canviant rol' });
    }
  };

  const openResetDialog = (target: User) => {
    setResetTarget(target);
    setResetPasswordVal('');
    dialogRef.current?.showModal();
  };

  const handleResetPassword = async (e: FormEvent) => {
    e.preventDefault();
    if (!resetTarget) return;
    setResetting(true);
    setFeedback(null);
    try {
      await resetUserPassword(resetTarget.id, resetPasswordVal);
      dialogRef.current?.close();
      setFeedback({ type: 'ok', text: `Contrasenya restablerta per a ${resetTarget.name}.` });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error restablint contrasenya' });
    } finally {
      setResetting(false);
    }
  };

  const handleDelete = async (target: User) => {
    if (!window.confirm(`Eliminar l'usuari ${target.name} (${target.email}) i totes les seves dades?`)) {
      return;
    }
    setFeedback(null);
    try {
      await deleteUser(target.id);
      setUsers((prev) => prev.filter((u) => u.id !== target.id));
      setFeedback({ type: 'ok', text: `Usuari ${target.name} eliminat.` });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error eliminant usuari' });
    }
  };

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-semibold text-white">Gestió d&apos;usuaris</h1>
        <p className="text-sm text-slate-400">Només accessible per al compte master</p>
      </div>

      {feedback && (
        <div
          role="status"
          className={`rounded-xl border px-4 py-3 text-sm ${
            feedback.type === 'ok'
              ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200'
              : 'border-rose-500/40 bg-rose-500/10 text-rose-200'
          }`}
        >
          {feedback.text}
        </div>
      )}

      {/* Formulari creació */}
      <form onSubmit={handleCreate} className="space-y-4 rounded-2xl border border-slate-800 bg-slate-900/60 p-5">
        <div className="flex items-center gap-2 text-base font-semibold text-white">
          <UserPlus className="h-5 w-5 text-emerald-400" aria-hidden="true" />
          <h2>Crear nou usuari</h2>
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <div>
            <label htmlFor="adm-name" className="mb-1 block text-xs text-slate-400">Nom</label>
            <input
              id="adm-name"
              type="text"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="adm-email" className="mb-1 block text-xs text-slate-400">Correu electrònic</label>
            <input
              id="adm-email"
              type="email"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="adm-pass" className="mb-1 block text-xs text-slate-400">Contrasenya inicial (mínim 8)</label>
            <input
              id="adm-pass"
              type="password"
              required
              minLength={8}
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="adm-role" className="mb-1 block text-xs text-slate-400">Rol</label>
            <select
              id="adm-role"
              value={role}
              onChange={(e) => setRole(e.target.value as UserRole)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            >
              <option value="user">Usuari estàndard</option>
              <option value="master">Master</option>
            </select>
          </div>
        </div>

        <fieldset className="rounded-xl border border-slate-800 bg-slate-950/60 p-3.5">
          <legend className="px-1 text-xs font-medium uppercase tracking-wider text-slate-400">
            Importació opcional (buit per defecte)
          </legend>
          <div className="mt-1 grid gap-2 text-sm text-slate-300 sm:grid-cols-3">
            <label className="flex min-h-[36px] cursor-pointer items-center gap-2">
              <input type="checkbox" checked={impMeals} onChange={(e) => setImpMeals(e.target.checked)} className="h-4 w-4 accent-emerald-500" />
              <span>Plantilles d&apos;àpats</span>
            </label>
            <label className="flex min-h-[36px] cursor-pointer items-center gap-2">
              <input type="checkbox" checked={impCarbs} onChange={(e) => setImpCarbs(e.target.checked)} className="h-4 w-4 accent-emerald-500" />
              <span>Equivalències carbs</span>
            </label>
            <label className="flex min-h-[36px] cursor-pointer items-center gap-2">
              <input type="checkbox" checked={impWorkouts} onChange={(e) => setImpWorkouts(e.target.checked)} className="h-4 w-4 accent-emerald-500" />
              <span>Rutina base</span>
            </label>
          </div>
        </fieldset>

        <button
          type="submit"
          disabled={creating}
          className="min-h-[44px] rounded-xl bg-emerald-500 px-5 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
        >
          {creating ? 'Creant...' : 'Crear usuari'}
        </button>
      </form>

      {/* Llistat d'usuaris */}
      <section className="space-y-3">
        <h2 className="text-base font-semibold text-white">Usuaris registrats ({users.length})</h2>
        {loading ? (
          <div className="h-28 animate-pulse rounded-2xl bg-slate-900" />
        ) : (
          <div className="space-y-2.5">
            {users.map((u) => {
              const isSelf = u.id === currentUser?.id;
              return (
                <div
                  key={u.id}
                  className="flex flex-col justify-between gap-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4 sm:flex-row sm:items-center"
                >
                  <div>
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-semibold text-white">{u.name}</span>
                      <span
                        className={`rounded-full px-2 py-0.5 text-xs font-medium ${
                          u.role === 'master'
                            ? 'bg-sky-500/15 text-sky-300'
                            : 'bg-slate-800 text-slate-300'
                        }`}
                      >
                        {u.role}
                      </span>
                      {!u.is_active && (
                        <span className="rounded-full bg-rose-500/15 px-2 py-0.5 text-xs text-rose-300">
                          Desactivat
                        </span>
                      )}
                      {isSelf && (
                        <span className="text-xs text-emerald-400">(Tu)</span>
                      )}
                    </div>
                    <p className="text-xs text-slate-400">{u.email}</p>
                  </div>

                  <div className="flex flex-wrap items-center gap-2">
                    <button
                      type="button"
                      disabled={isSelf}
                      onClick={() => void handleToggleRole(u)}
                      className="min-h-[36px] rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-slate-200 hover:bg-slate-800 disabled:opacity-40"
                    >
                      {u.role === 'master' ? 'Fer user' : 'Fer master'}
                    </button>
                    <button
                      type="button"
                      disabled={isSelf}
                      onClick={() => void handleToggleActive(u)}
                      className="min-h-[36px] rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-slate-200 hover:bg-slate-800 disabled:opacity-40"
                    >
                      {u.is_active ? 'Desactivar' : 'Activar'}
                    </button>
                    <button
                      type="button"
                      onClick={() => openResetDialog(u)}
                      aria-label={`Restablir contrasenya de ${u.name}`}
                      className="inline-flex min-h-[36px] items-center gap-1 rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-slate-200 hover:bg-slate-800"
                    >
                      <KeyRound className="h-3.5 w-3.5" aria-hidden="true" />
                      <span>Clau</span>
                    </button>
                    <button
                      type="button"
                      disabled={isSelf}
                      onClick={() => void handleDelete(u)}
                      aria-label={`Eliminar ${u.name}`}
                      className="inline-flex min-h-[36px] items-center rounded-lg border border-rose-500/30 bg-rose-500/10 px-2.5 text-xs text-rose-300 hover:bg-rose-500/20 disabled:opacity-40"
                    >
                      <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>

      <dialog
        ref={dialogRef}
        className="m-auto w-full max-w-sm rounded-2xl border border-slate-700 bg-slate-900 p-5 text-slate-100 backdrop:bg-black/70"
      >
        <form onSubmit={handleResetPassword} className="space-y-4">
          <h3 className="text-base font-semibold text-white">
            Restablir contrasenya · {resetTarget?.name}
          </h3>
          <div>
            <label htmlFor="reset-pwd-input" className="mb-1 block text-xs text-slate-400">
              Nova contrasenya (mínim 8 caràcters)
            </label>
            <input
              id="reset-pwd-input"
              type="password"
              required
              minLength={8}
              value={resetPasswordVal}
              onChange={(e) => setResetPasswordVal(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => dialogRef.current?.close()}
              className="min-h-[40px] rounded-xl border border-slate-700 px-3.5 text-sm text-slate-300"
            >
              Cancel·lar
            </button>
            <button
              type="submit"
              disabled={resetting}
              className="min-h-[40px] rounded-xl bg-emerald-500 px-4 text-sm font-semibold text-slate-950 disabled:opacity-50"
            >
              {resetting ? 'Desant...' : 'Confirmar'}
            </button>
          </div>
        </form>
      </dialog>
    </div>
  );
}
