import { useEffect, useId, useMemo, useRef, useState } from "react";
import { Search } from "@carbon/icons-react";
import type { OrganisationUnit } from "../../api/users";
import "./OrganisationHierarchyPicker.css";

type Props = {
  label?: string;
  /** Shows the required mark; every current use needs a selection. */
  required?: boolean;
  helpText?: string;
  selectedName?: string;
  emptyText?: string;
  units: OrganisationUnit[];
  selectedID: number | null;
  onSelect: (id: number | null) => void;
  loading: boolean;
  error: string;
  onRetry: () => void;
};

export function OrganisationHierarchyPicker({ label = "Facility", required = true, helpText = "Select a facility.", selectedName, emptyText = "No active organisations are available in your scope.", units, selectedID, onSelect, loading, error, onRetry }: Props) {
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
  const { roots, children, byID, visible } = useMemo(() => {
    const byID = new Map(units.map((unit) => [unit.id, unit]));
    const children = new Map<number, OrganisationUnit[]>();
    const roots: OrganisationUnit[] = [];
    for (const unit of units) {
      if (unit.parent_id == null || !byID.has(unit.parent_id)) roots.push(unit);
      else {
        const siblings = children.get(unit.parent_id) ?? [];
        siblings.push(unit);
        children.set(unit.parent_id, siblings);
      }
    }
    const visible = new Set<number>();
    const term = query.trim().toLocaleLowerCase();
    for (const unit of units) {
      if (!term || unit.org_unit_name.toLocaleLowerCase().includes(term)) {
        let current: OrganisationUnit | undefined = unit;
        const visited = new Set<number>();
        while (current && !visited.has(current.id)) {
          visited.add(current.id);
          visible.add(current.id);
          current = current.parent_id == null ? undefined : byID.get(current.parent_id);
        }
      }
    }
    return { roots, children, byID, visible };
  }, [units, query]);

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
    if (ancestors.has(unit.id) || !visible.has(unit.id)) return null;
    const path = new Set(ancestors).add(unit.id);
    const descendants = (children.get(unit.id) ?? []).filter((child) => !path.has(child.id) && visible.has(child.id));
    const isExpanded = query.trim() !== "" || expanded.has(unit.id);
    return <li key={unit.id}>
      <div className={`organisation-hierarchy-row${selectedID === unit.id ? " is-selected" : ""}`} style={{ paddingLeft: `${12 + depth * 20}px` }}>
        {descendants.length > 0
          ? <button type="button" className="organisation-hierarchy-toggle" aria-label={`${isExpanded ? "Collapse" : "Expand"} ${unit.org_unit_name}`} aria-expanded={isExpanded} disabled={!!query.trim()} onClick={() => toggle(unit.id, isExpanded)}><span aria-hidden="true">{isExpanded ? "▾" : "▸"}</span></button>
          : <span className="organisation-hierarchy-leaf" />}
        {unit.selectable === false
          ? <span>{unit.org_unit_name}</span>
          : <label><input type="checkbox" checked={selectedID === unit.id} onChange={() => onSelect(selectedID === unit.id ? null : unit.id)} /><span>{unit.org_unit_name}</span></label>}
      </div>
      {descendants.length > 0 && isExpanded && <ul>{descendants.map((child) => branch(child, path, depth + 1))}</ul>}
    </li>;
  }

  return <fieldset ref={pickerRef} className="organisation-hierarchy-picker" onKeyDown={(event) => { if (event.key === "Escape") { event.stopPropagation(); setOpen(false); } }}>
    <legend>{label}{required && <span className="required-mark" aria-hidden="true">*</span>}</legend>
    {/* The panel floats over the fields below instead of pushing them down. */}
    <div className="organisation-hierarchy-anchor">
    <button type="button" className="organisation-hierarchy-heading" aria-expanded={open} aria-controls={panelID} onClick={togglePicker}>
      <span>{selected?.org_unit_name ?? selectedName ?? "Select organisation"}</span><span aria-hidden="true">{open ? "▴" : "▾"}</span>
    </button>
    {open && <div id={panelID} className="organisation-hierarchy-panel">
      <div className="organisation-hierarchy-search"><Search size={20} aria-hidden="true" /><input type="search" aria-label="Search organisations" placeholder="Search..." value={query} onChange={(event) => setQuery(event.target.value)} onKeyDown={(event) => { if (event.key === "Enter") event.preventDefault(); }} /></div>
      <div className="organisation-hierarchy-scroll" aria-label="Organisation hierarchy">
        {loading ? <p role="status">Loading organisation hierarchy…</p>
          : error ? <div role="alert"><p>{error}</p><button type="button" onClick={onRetry}>Retry</button></div>
          : roots.length === 0 ? <p role="status">{units.length ? "The organisation hierarchy has no valid root. Check its parent links." : emptyText}</p>
          : visible.size === 0 ? <p role="status">No organisations match your search.</p>
          : <ul className="organisation-hierarchy-tree">{roots.map((unit) => branch(unit, new Set()))}</ul>}
      </div>
    </div>}
    </div>
    <p className="organisation-hierarchy-help">{helpText}</p>
  </fieldset>;
}
