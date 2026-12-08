import { useEffect, useState, type ReactNode } from "react";
import { Pagination, Search } from "@carbon/react";
export function ListPage({ children, className = "" }: { children: ReactNode; className?: string }) {
 return <section className={`resource-browser ${className}`}>{children}</section>;
}
export function PageHeading({ children }: { children: ReactNode }) {
 return <header className="users-heading">{children}</header>;
}
export function ListPageFooter({ children }: { children: ReactNode }) {
 return <footer>{children}</footer>;
}
/** Search box shown in a list page's heading actions, next to its filter. */
export function TableSearch({ id, label, placeholder, value, onChange }: { id: string; label: string; placeholder?: string; value: string; onChange: (value: string) => void }) {
 return <Search className="table-search" id={id} labelText={label} placeholder={placeholder ?? label} value={value} onChange={(event) => onChange(event.target.value)} size="md" />;
}

/** Page sizes every table offers. */
export const TABLE_PAGE_SIZES = [15, 30, 50, 100];
/** Rows a table shows before the user picks another page size. */
export const DEFAULT_TABLE_PAGE_SIZE = TABLE_PAGE_SIZES[0];

/** Pager shown under a table, with the shared page-size options. */
export function TablePagination({ page, pageSize, totalItems, onChange }: { page: number; pageSize: number; totalItems: number; onChange: (page: number, pageSize: number) => void }) {
 return <Pagination className="table-pagination" page={page} pageSize={pageSize} pageSizes={TABLE_PAGE_SIZES} totalItems={totalItems} itemsPerPageText="Items per page:" backwardText="Previous page" forwardText="Next page" onChange={({ page: next, pageSize: size }) => onChange(size === pageSize ? next : 1, size)} />;
}

/** Client-side paging of a list; returns to page 1 whenever `resetKey` changes. */
export function usePagination<T>(items: T[], resetKey: unknown = "") {
 const [page, setPage] = useState(1);
 const [pageSize, setPageSize] = useState(TABLE_PAGE_SIZES[0]);
 useEffect(() => { setPage(1); }, [resetKey]);
 const pageCount = Math.max(1, Math.ceil(items.length / pageSize));
 const current = Math.min(page, pageCount);
 const pageItems = items.slice((current - 1) * pageSize, current * pageSize);
 const pager = <TablePagination page={current} pageSize={pageSize} totalItems={items.length} onChange={(next, size) => { setPage(next); setPageSize(size); }} />;
 return { page: current, pageSize, pageItems, pager };
}
