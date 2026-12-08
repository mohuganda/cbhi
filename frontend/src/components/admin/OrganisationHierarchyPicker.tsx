import { useDeferredValue, useEffect, useId, useMemo, useRef, useState } from "react";
import { Search } from "@carbon/icons-react";
import type { OrganisationUnit } from "../../api/users";
import "./OrganisationHierarchyPicker.css";

/** Most search matches drawn at once; national users can see over 10,000 units. */
export const SEARCH_RESULT_LIMIT = 100;

type Props = {
  units: OrganisationUnit[];
  selectedID: number | null;
  onSelect: (id: number | null) => void;
  loading: boolean;
  error: string;
  onRetry: () => void;
};

export function OrganisationHierarchyPicker({ units, selectedID, onSelect, loading, error, onRetry }: Props) {
  const panelID = useId();
  const pickerRef = useRef<HTMLFieldSetElement>(null);
  const [expanded, setExpanded] = useState<Set<number>>(new Set());
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  useEffect(() => {
    if (!open) return;
    function closeOutside(event: PointerEvent | FocusEvent) {
      if (event.target instanceof Node && !pickerRef.current?.contains(event.target)) {
        setOpen(false);
      }
    }
    document.addEventListener("pointerdown", closeOutside, true);
    document.addEventListener("focusin", closeOutside);
    return () => {
      document.removeEventListener("pointerdown", closeOutside, true);
      document.removeEventListener("focusin", closeOutside);
    };
  }, [open]);
  // The tree depends only on the units, so it is built once, not on every keystroke.
  const { roots, children, byID, names } = useMemo(() => {
    const byID = new Map(units.map((unit) => [unit.id, unit]));
    const children = new Map<number, OrganisationUnit[]>();
    const roots: OrganisationUnit[] = [];
    const names = new Map<number, string>();
    for (const unit of units) {
      names.set(unit.id, unit.org_unit_name.toLocaleLowerCase());
      if (unit.parent_id == null || !byID.has(unit.parent_id)) roots.push(unit);
      else {
        const siblings = children.get(unit.parent_id) ?? [];
        siblings.push(unit);
        children.set(unit.parent_id, siblings);
      }
    }
    return { roots, children, byID, names };
  }, [units]);
  // Searching runs at low priority so typing stays responsive, and draws at most
  // SEARCH_RESULT_LIMIT matches with their ancestors; null means show everything.
  const searchTerm = useDeferredValue(query.trim().toLocaleLowerCase());
  const { visible, matches, truncated } = useMemo(() => {
    if (!searchTerm) return { visible: null, matches: 0, truncated: false };
    const visible = new Set<number>();
    let matches = 0;
    for (const unit of units) {
      if (!names.get(unit.id)?.includes(searchTerm)) continue;
      if (++matches > SEARCH_RESULT_LIMIT) break;
      let current: OrganisationUnit | undefined = unit;
      while (current && !visible.has(current.id)) {
        visible.add(current.id);
        current = current.parent_id == null ? undefined : byID.get(current.parent_id);
      }
    }
    return { visible, matches: Math.min(matches, SEARCH_RESULT_LIMIT), truncated: matches > SEARCH_RESULT_LIMIT };
  }, [units, names, byID, searchTerm]);
  const isVisible = (id: number) => visible == null || visible.has(id);

  const selected = selectedID == null ? undefined : byID.get(selectedID);
  function toggle(id: number, isExpanded: boolean) {
    setExpanded((previous) => {
      const next = new Set(previous);
      if (isExpanded) next.delete(id); else next.add(id);
      return next;
    });
  }
  function togglePicker() {
    if (!open) {
      setQuery("");
      // Reveal the saved selection when reopening the picker.
      const path = new Set<number>();
      let parent = selected?.parent_id;
      while (parent != null && !path.has(parent)) {
        path.add(parent);
        parent = byID.get(parent)?.parent_id;
      }
      setExpanded((previous) => new Set([...previous, ...path]));
    }
    setOpen(!open);
  }
  function branch(unit: OrganisationUnit, ancestors: Set<number>, depth = 0) {
    if (ancestors.has(unit.id) || !isVisible(unit.id)) return null;
    const path = new Set(ancestors).add(unit.id);
    const descendants = (children.get(unit.id) ?? []).filter((child) => !path.has(child.id) && isVisible(child.id));
    const isExpanded = visible != null || expanded.has(unit.id);
    return <li key={unit.id}>
      <div className={`organisation-hierarchy-row${selectedID === unit.id ? " is-selected" : ""}`} style={{ paddingLeft: `${12 + depth * 20}px` }}>
        {descendants.length > 0
          ? <button type="button" className="organisation-hierarchy-toggle" aria-label={`${isExpanded ? "Collapse" : "Expand"} ${unit.org_unit_name}`} aria-expanded={isExpanded} disabled={visible != null} onClick={() => toggle(unit.id, isExpanded)}><span aria-hidden="true">{isExpanded ? "▾" : "▸"}</span></button>
          : <span className="organisation-hierarchy-leaf" />}
        {unit.selectable === false
          ? <span>{unit.org_unit_name}</span>
          : <label><input type="checkbox" checked={selectedID === unit.id} onChange={() => onSelect(selectedID === unit.id ? null : unit.id)} /><span>{unit.org_unit_name}</span></label>}
      </div>
      {descendants.length > 0 && isExpanded && <ul>{descendants.map((child) => branch(child, path, depth + 1))}</ul>}
    </li>;
  }

  return <fieldset ref={pickerRef} className="organisation-hierarchy-picker" onKeyDown={(event) => { if (event.key === "Escape") { event.stopPropagation(); setOpen(false); } }}>
    <legend>Facility</legend>
    <button type="button" className="organisation-hierarchy-heading" aria-expanded={open} aria-controls={panelID} onClick={togglePicker}>
      <span>{selected?.org_unit_name ?? "Select organisation"}</span><span aria-hidden="true">{open ? "▴" : "▾"}</span>
    </button>
    {open && <div id={panelID} className="organisation-hierarchy-panel">
      <div className="organisation-hierarchy-search"><Search size={20} aria-hidden="true" /><input type="search" aria-label="Search organisations" placeholder="Search..." value={query} onChange={(event) => setQuery(event.target.value)} onKeyDown={(event) => { if (event.key === "Enter") event.preventDefault(); }} /></div>
      <div className="organisation-hierarchy-scroll" aria-label="Organisation hierarchy">
        {loading ? <p role="status">Loading organisation hierarchy…</p>
          : error ? <div role="alert"><p>{error}</p><button type="button" onClick={onRetry}>Retry</button></div>
          : roots.length === 0 ? <p role="status">{units.length ? "The organisation hierarchy has no valid root. Check its parent links." : "No active organisations are available in your scope. An administrator must assign your account to an organisation."}</p>
          : visible != null && visible.size === 0 ? <p role="status">No organisations match your search.</p>
          : <>{truncated && <p className="organisation-hierarchy-more" role="status">Showing the first {matches} matches. Type more of the name to narrow the list.</p>}<ul className="organisation-hierarchy-tree">{roots.map((unit) => branch(unit, new Set()))}</ul></>}
      </div>
    </div>}
    <p className="organisation-hierarchy-help">Select a facility.</p>
  </fieldset>;
}
