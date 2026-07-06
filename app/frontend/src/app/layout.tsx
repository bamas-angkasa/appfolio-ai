import "./styles.css";
export default function Layout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en">
      <body>
        <header>
          <strong>AppFolio Data</strong>
          <nav>
            <a href="/">Work orders</a>
            <a href="/sync-runs">Sync runs</a>
            <a href="/data/properties">Canonical data</a>
            <a href="/communications">Communications</a>
            <a href="/integration-health">Health</a>
          </nav>
        </header>
        <main>{children}</main>
      </body>
    </html>
  );
}
