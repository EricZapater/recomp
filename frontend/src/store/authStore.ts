import { create } from 'zustand';
import * as authApi from '../api/auth';
import { clearTokens, getAccessToken, getRefreshToken, setOnSessionExpired, setTokens } from '../api/client';
import type { ImportDefaultsPayload, User } from '../types/api';

interface AuthState {
  user: User | null;
  needsSetup: boolean;
  initializing: boolean;
  bootstrap: () => Promise<void>;
  setupMaster: (payload: {
    email: string;
    name: string;
    password: string;
    import_defaults: ImportDefaultsPayload;
  }) => Promise<void>;
  login: (email: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
}

export const useAuthStore = create<AuthState>((set) => {
  setOnSessionExpired(() => {
    set({ user: null });
  });

  return {
    user: null,
    needsSetup: false,
    initializing: true,

    bootstrap: async () => {
      set({ initializing: true });
      try {
        const status = await authApi.fetchSetupStatus();
        if (status.needs_setup) {
          clearTokens();
          set({ needsSetup: true, user: null, initializing: false });
          return;
        }

        const hasToken = Boolean(getAccessToken() || getRefreshToken());
        if (!hasToken) {
          set({ needsSetup: false, user: null, initializing: false });
          return;
        }

        const me = await authApi.fetchMe();
        set({ needsSetup: false, user: me, initializing: false });
      } catch {
        clearTokens();
        set({ user: null, initializing: false });
      }
    },

    setupMaster: async (payload) => {
      const res = await authApi.setupMaster(payload);
      setTokens(res.access_token, res.refresh_token);
      set({ user: res.user, needsSetup: false });
    },

    login: async (email, password) => {
      const res = await authApi.login(email, password);
      setTokens(res.access_token, res.refresh_token);
      set({ user: res.user, needsSetup: false });
    },

    logout: async () => {
      const refreshToken = getRefreshToken();
      clearTokens();
      set({ user: null });
      try {
        await authApi.logout(refreshToken);
      } catch {
        // ignore network errors on logout
      }
    },
  };
});
