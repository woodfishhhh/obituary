import type { Copy } from "@/copy";
import { repo } from "@/copy";
import { LanguageMenu } from "@/components/language-menu";
import { localeOf } from "@/locales";
import { siteLink } from "@/lib/links";

export function Nav({ c }: { c: Copy }) {
  const links = [
    { href: "#features", label: c.nav.features },
    { href: "#window", label: c.nav.window },
    { href: "#life", label: c.nav.life },
    { href: "#developers", label: c.nav.developers },
  ];
  return (
    <header className="fixed inset-x-0 top-3 z-50 px-3">
      <nav
        aria-label={c.a11y.mainNav}
        className="mx-auto flex h-14 max-w-[1240px] items-center gap-1 rounded-full border border-line/80 bg-paper/75 pr-1.5 pl-3 shadow-nav backdrop-blur-md sm:gap-2 sm:pr-2 sm:pl-4"
      >
        <a href={siteLink(localeOf(c.lang).path)} className="mr-0.5 flex shrink-0 items-center gap-2 rounded-full py-1 font-semibold text-ink sm:mr-2 sm:pr-2">
          <img src={`${import.meta.env.BASE_URL}icon-128.png`} alt="" width={32} height={32} className="size-7 shrink-0 sm:size-8" />
          <span className="max-sm:sr-only">{c.a11y.brand}</span>
        </a>
        <ul className="hidden items-center gap-1 md:flex">
          {links.map((l) => (
            <li key={l.href}>
              <a href={l.href} className="rounded-full px-2 py-2 text-sm whitespace-nowrap text-ink-2 transition-colors hover:bg-paper-3 hover:text-ink sm:px-3">
                {l.label}
              </a>
            </li>
          ))}
        </ul>
        <div className="ml-auto flex shrink-0 items-center gap-0.5 sm:gap-1">
          <a href={siteLink(c.docs)} className="rounded-full px-1.5 py-2 text-[13px] font-medium whitespace-nowrap text-ink transition-colors hover:bg-paper-3 sm:px-3 sm:text-sm">
            {c.nav.docs}
          </a>
          <LanguageMenu c={c} />
          <a href={siteLink(c.lang === 'zh' ? 'blog/' : 'blog/en/')} className="rounded-full px-1.5 py-2 text-[13px] font-medium whitespace-nowrap text-ink hover:bg-paper-3 sm:px-3 sm:text-sm">
            {c.nav.blog}
          </a>
          <a href={repo} className="rounded-full bg-ink px-2.5 py-1.5 text-[13px] font-medium whitespace-nowrap text-paper transition-colors hover:bg-ink-2 sm:px-4 sm:py-2 sm:text-sm">
            GitHub
          </a>
        </div>
      </nav>
    </header>
  );
}
