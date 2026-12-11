import { useState, type ReactNode } from "react";
import { NavLink, useLocation } from "react-router";
import { useSession } from "../../lib/session";

const links = [
  { to: "/", label: "Dashboard", end: true },
  { to: "/calendar", label: "Calendar" },
  { to: "/tasks", label: "Tasks" },
  { to: "/notes", label: "Notes" },
  { to: "/finance", label: "Finance" },
  { to: "/schedules", label: "Schedules" },
];

export default function AppShell({ children }: { children: ReactNode }) {
  const { logout } = useSession();
  const [logoutFailed, setLogoutFailed] = useState(false);
  const { pathname } = useLocation();

  const onLogout = () => {
    setLogoutFailed(false);
    logout().catch(() => setLogoutFailed(true));
  };

  return (
    <div className="min-h-screen bg-base-100 text-base-content">
      <nav className="navbar border-b border-base-300 bg-base-200 px-4">
        <div className="navbar-start">
          <span className="text-lg font-semibold">Noted</span>
        </div>
        <div className="navbar-center gap-1">
          {links.map((l) => (
            <NavLink
              key={l.to}
              to={l.to}
              end={l.end === true}
              className={({ isActive }) =>
                `btn btn-ghost btn-sm ${isActive ? "btn-active" : ""}`
              }
            >
              {l.label}
            </NavLink>
          ))}
        </div>
        <div className="navbar-end gap-2">
          {logoutFailed && (
            <span className="text-xs text-error" role="alert">
              Logout failed
            </span>
          )}
          <button className="btn btn-ghost btn-sm" onClick={onLogout}>
            Log out
          </button>
        </div>
      </nav>
      {/* Calendar spans the full width; every other page stays centered. */}
      <main
        className={pathname === "/calendar" ? "p-4" : "mx-auto max-w-5xl p-4"}
      >
        {children}
      </main>
    </div>
  );
}
