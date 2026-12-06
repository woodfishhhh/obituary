import { createContext, useContext, useState, type ReactNode } from "react";
import { FileIcon, FolderIcon, FolderOpenIcon } from "lucide-react";
import { cn } from "@/lib/utils";

interface TreeCtx {
  expanded: Set<string>;
  toggle: (id: string) => void;
  indicator: boolean;
}

const Ctx = createContext<TreeCtx>({ expanded: new Set(), toggle: () => {}, indicator: true });

export function Tree({
  className,
  initialExpandedItems = [],
  indicator = true,
  children,
}: {
  className?: string;
  initialExpandedItems?: string[];
  indicator?: boolean;
  children: ReactNode;
}) {
  const [expanded, setExpanded] = useState(() => new Set(initialExpandedItems));
  const toggle = (id: string) =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  return (
    <Ctx.Provider value={{ expanded, toggle, indicator }}>
      <div className={cn("overflow-hidden", className)} role="tree">
        <div className="flex flex-col gap-1">{children}</div>
      </div>
    </Ctx.Provider>
  );
}

export function Folder({
  element,
  value,
  className,
  children,
}: {
  element: string;
  value: string;
  className?: string;
  children?: ReactNode;
}) {
  const { expanded, toggle, indicator } = useContext(Ctx);
  const open = expanded.has(value);
  return (
    <div role="treeitem" aria-expanded={open} className={className}>
      <button
        type="button"
        onClick={() => toggle(value)}
        className="flex items-center gap-1.5 rounded-md px-1 py-0.5 text-sm font-medium text-ink hover:bg-paper-2"
      >
        {open ? <FolderOpenIcon className="size-4 text-cobalt" aria-hidden="true" /> : <FolderIcon className="size-4 text-cobalt" aria-hidden="true" />}
        <span>{element}</span>
      </button>
      {open && (
        <div className={cn("ml-3.5 mt-1 flex flex-col gap-1 pl-3", indicator && "border-l border-line")}>
          {children}
        </div>
      )}
    </div>
  );
}

export function File({
  value: _value,
  fileIcon,
  isSelectable = true,
  className,
  children,
}: {
  value: string;
  fileIcon?: ReactNode;
  isSelectable?: boolean;
  className?: string;
  children: ReactNode;
}) {
  return (
    <div
      role="treeitem"
      className={cn(
        "flex items-center gap-1.5 rounded-md px-1 py-0.5 text-sm text-ink-2",
        isSelectable && "hover:bg-paper-2",
        className,
      )}
    >
      {fileIcon ?? <FileIcon className="size-4" aria-hidden="true" />}
      {children}
    </div>
  );
}
