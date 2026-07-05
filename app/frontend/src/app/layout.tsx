import "./styles.css";
export default function Layout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>
        <header>
          <strong>Maintenance Inbox</strong>
          <nav>
            <a href="/">Work orders</a>
            <a href="/sync-runs">Sync runs</a>
          </nav>
        </header>
        <main>{children}</main>
      </body>
    </html>
  );
}
