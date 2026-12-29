"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import type { components } from "@/lib/api/schema";
import { BrowserAPIError, browserRequest } from "@/lib/api/browser";
import { clearResourceCache } from "@/lib/use-resource";

type Session = components["schemas"]["Session"];
type User = components["schemas"]["User"];
type Role = components["schemas"]["Role"];
type SessionStatus = "loading" | "anonymous" | "authenticated";

type SessionContextValue = {
  demoEnabled: boolean;
  status: SessionStatus;
  user: User | null;
  login: (email: string, password: string) => Promise<User>;
  demoLogin: (role: Role) => Promise<User>;
  logout: () => Promise<void>;
  request: <T>(path: string, init?: RequestInit) => Promise<T>;
};

const SessionContext = createContext<SessionContextValue | null>(null);

export function actorHome(role: Role) {
  if (role === "seller") return "/seller";
  if (role === "admin") return "/admin";
  return "/";
}

export function SessionProvider({
  children,
  demoEnabled,
}: {
  children: ReactNode;
  demoEnabled: boolean;
}) {
  const [status, setStatus] = useState<SessionStatus>("loading");
  const [user, setUser] = useState<User | null>(null);
  const tokenRef = useRef("");
  const userIdRef = useRef("");
  const refreshRef = useRef<Promise<string> | null>(null);

  useEffect(() => {
    const root = document.documentElement;
    const usePointer = () => {
      root.dataset.focusModality = "pointer";
    };
    const useKeyboard = (event: KeyboardEvent) => {
      if (event.key === "Tab") root.dataset.focusModality = "keyboard";
    };

    window.addEventListener("pointerdown", usePointer, true);
    window.addEventListener("keydown", useKeyboard, true);
    return () => {
      window.removeEventListener("pointerdown", usePointer, true);
      window.removeEventListener("keydown", useKeyboard, true);
      delete root.dataset.focusModality;
    };
  }, []);

  const clearSession = useCallback(() => {
    tokenRef.current = "";
    userIdRef.current = "";
    clearResourceCache();
    setUser(null);
    setStatus("anonymous");
  }, []);

  const acceptSession = useCallback((session: Session) => {
    tokenRef.current = session.accessToken;
    if (userIdRef.current !== session.user.id) clearResourceCache();
    userIdRef.current = session.user.id;
    setUser(session.user);
    setStatus("authenticated");
    return session.user;
  }, []);

  const refresh = useCallback(async () => {
    if (refreshRef.current) return refreshRef.current;
    refreshRef.current = (async () => {
      try {
        const session = await browserRequest<Session>(
          "/auth/refresh",
          undefined,
          { method: "POST" },
        );
        acceptSession(session);
        return session.accessToken;
      } catch (error) {
        clearSession();
        throw error;
      } finally {
        refreshRef.current = null;
      }
    })();
    return refreshRef.current;
  }, [acceptSession, clearSession]);

  useEffect(() => {
    void refresh().catch(() => undefined);
  }, [refresh]);

  const request = useCallback(
    async <T,>(path: string, init?: RequestInit) => {
      const send = async (token: string) => {
        try {
          return await browserRequest<T>(path, token, init);
        } finally {
          // A write can change any cached page (cart, orders, listings).
          if (init?.method && init.method !== "GET") clearResourceCache();
        }
      };
      try {
        return await send(tokenRef.current);
      } catch (error) {
        if (
          !(error instanceof BrowserAPIError) ||
          error.status !== 401 ||
          path.startsWith("/auth/")
        )
          throw error;
        const token = await refresh();
        return send(token);
      }
    },
    [refresh],
  );

  const login = useCallback(
    async (email: string, password: string) => {
      const session = await browserRequest<Session>("/auth/login", undefined, {
        method: "POST",
        body: JSON.stringify({ email, password }),
      });
      return acceptSession(session);
    },
    [acceptSession],
  );

  const demoLogin = useCallback(
    async (role: Role) => {
      const session = await browserRequest<Session>(
        "/auth/demo-login",
        undefined,
        {
          method: "POST",
          body: JSON.stringify({ role }),
        },
      );
      return acceptSession(session);
    },
    [acceptSession],
  );

  const logout = useCallback(async () => {
    try {
      await browserRequest<void>("/auth/logout", tokenRef.current, {
        method: "POST",
      });
    } finally {
      clearSession();
    }
  }, [clearSession]);

  const value = useMemo<SessionContextValue>(
    () => ({
      demoEnabled,
      status,
      user,
      login,
      demoLogin,
      logout,
      request,
    }),
    [demoEnabled, status, user, login, demoLogin, logout, request],
  );

  return (
    <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
  );
}

export function useSession() {
  const context = useContext(SessionContext);
  if (!context)
    throw new Error("useSession must be used inside SessionProvider");
  return context;
}
