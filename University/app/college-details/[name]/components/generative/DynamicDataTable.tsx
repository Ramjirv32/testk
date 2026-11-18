'use client';

import React, { useMemo, useState } from 'react';
import { pathToSourceLabel, formatMoneyValue } from '../../types';
import {
  useReactTable,
  getCoreRowModel,
  getSortedRowModel,
  getFilteredRowModel,
  getPaginationRowModel,
  flexRender,
  ColumnDef,
  SortingState,
} from '@tanstack/react-table';

export interface DynamicDataTableProps {
  title?: string;
  subtitle?: string;
  columns?: Array<{ header: string; accessorKey: string }>;
  data: Array<Record<string, any>>;
  pageSize?: number;
}

export default function DynamicDataTable({
  title,
  subtitle,
  columns: propColumns,
  data = [],
  pageSize = 10,
}: DynamicDataTableProps) {
  const [sorting, setSorting] = useState<SortingState>([]);
  const [globalFilter, setGlobalFilter] = useState('');

  // Safely format cell values without ever showing raw stringified JSON, bare money >= 100000, or leaked data paths
  const formatCellValue = (val: any): React.ReactNode => {
    if (val === null || val === undefined || val === '') return '-';
    if (typeof val === 'boolean') return val ? 'Yes' : 'No';
    if (typeof val === 'number') {
      if (val >= 100000) {
        return formatMoneyValue(val);
      }
      return val.toLocaleString();
    }
    if (typeof val === 'object') {
      if (Array.isArray(val)) {
        return val.map((v) => (typeof v === 'object' ? v.name || v.title || v.year || JSON.stringify(v) : String(v))).join(', ');
      }
      if (val.name) return String(val.name);
      if (val.title) return String(val.title);
      if (val.label && val.value) return `${val.label}: ${val.value}`;
      if (val.value !== undefined) return String(val.value);
      const entries = Object.entries(val).filter(([k, v]) => v != null && typeof v !== 'object');
      if (entries.length > 0) return entries.map(([k, v]) => `${k.replace(/_/g, ' ')}: ${v}`).join(' · ');
      return '-';
    }
    const s = String(val).trim();
    // Check if it's a numeric string >= 100000
    if (/^\d{5,}$/.test(s)) {
      const num = Number(s);
      if (num >= 100000) return formatMoneyValue(num);
    }
    // Check for leaked data path or dotted technical string (D2)
    if ((s.includes('.') || s.includes('_')) && /[a-z]/i.test(s) && !s.includes(' ')) {
      return pathToSourceLabel(s);
    }
    if ((s.startsWith('{') && s.endsWith('}')) || (s.startsWith('[') && s.endsWith(']'))) {
      try {
        const parsed = JSON.parse(s);
        return formatCellValue(parsed);
      } catch {
        // Not valid JSON
      }
    }
    return s;
  };

  // Dynamically generate column definitions if not provided
  const columns = useMemo<ColumnDef<Record<string, any>>[]>(() => {
    if (propColumns && propColumns.length > 0) {
      return propColumns.map((c: any) => ({
        header: c.header || c.label || c.title || c.accessorKey || c.key,
        accessorKey: c.accessorKey || c.key || c.dataKey,
        cell: (info) => formatCellValue(info.getValue()),
      }));
    }

    if (data.length === 0) return [];

    // Infer from first data row
    const keys = Object.keys(data[0]).filter((k) => !k.startsWith('_'));
    return keys.map((key) => ({
      header: key
        .replace(/_/g, ' ')
        .replace(/\b\w/g, (char) => char.toUpperCase()),
      accessorKey: key,
      cell: (info) => formatCellValue(info.getValue()),
    }));
  }, [propColumns, data]);

  const table = useReactTable({
    data,
    columns,
    state: {
      sorting,
      globalFilter,
    },
    onSortingChange: setSorting,
    onGlobalFilterChange: setGlobalFilter,
    getCoreRowModel: getCoreRowModel(),
    getSortedRowModel: getSortedRowModel(),
    getFilteredRowModel: getFilteredRowModel(),
    getPaginationRowModel: getPaginationRowModel(),
    initialState: {
      pagination: {
        pageSize,
      },
    },
  });

  if (!data || data.length === 0) {
    return (
      <div
        style={{
          padding: '24px',
          textAlign: 'center',
          color: 'var(--text-muted, #64748b)',
          background: 'var(--bg-main, #f8fafc)',
          borderRadius: '12px',
          border: '1px solid var(--border-color, #e2e8f0)',
        }}
      >
        No table records available.
      </div>
    );
  }

  return (
    <div
      style={{
        background: 'var(--card-bg, #ffffff)',
        borderRadius: '16px',
        border: '1px solid var(--border-color, #e2e8f0)',
        boxShadow: 'none',
        overflow: 'hidden',
        margin: '16px 0',
      }}
    >
      {/* Header Bar */}
      <div
        style={{
          padding: '16px 20px',
          borderBottom: '1px solid var(--border-color, #e2e8f0)',
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: '12px',
          background: 'var(--card-bg, #ffffff)',
        }}
      >
        <div>
          {title && (
            <h4
              style={{
                fontSize: '16px',
                fontWeight: 700,
                color: 'var(--secondary, #070642)',
                margin: 0,
              }}
            >
              {title}
            </h4>
          )}
          {subtitle && (
            <p style={{ fontSize: '13px', color: 'var(--text-muted, #64748b)', margin: '2px 0 0 0' }}>
              {subtitle}
            </p>
          )}
        </div>

        {/* Global Search */}
        <div style={{ position: 'relative', minWidth: '220px' }}>
          <input
            type="text"
            value={globalFilter ?? ''}
            onChange={(e) => setGlobalFilter(e.target.value)}
            placeholder="Search records..."
            style={{
              width: '100%',
              padding: '8px 12px 8px 32px',
              fontSize: '13px',
              borderRadius: '8px',
              border: '1px solid var(--border-color, #e2e8f0)',
              outline: 'none',
              background: 'var(--card-bg, #ffffff)',
              color: 'var(--text-dark, #1a202c)',
            }}
          />
          <span
            style={{
              position: 'absolute',
              left: '10px',
              top: '50%',
              transform: 'translateY(-50%)',
              color: 'var(--text-muted, #64748b)',
              fontSize: '14px',
              pointerEvents: 'none',
            }}
          >
            🔍
          </span>
        </div>
      </div>

      {/* Table Container */}
      <div style={{ overflowX: 'auto', width: '100%' }}>
        <table
          style={{
            width: '100%',
            borderCollapse: 'collapse',
            textAlign: 'left',
            fontSize: '13px',
          }}
        >
          <thead>
            {table.getHeaderGroups().map((headerGroup) => (
              <tr
                key={headerGroup.id}
                style={{
                  background: 'var(--primary-light, #fef1fb)',
                  borderBottom: '1px solid var(--border-color, #e2e8f0)',
                }}
              >
                {headerGroup.headers.map((header) => {
                  const isSortable = header.column.getCanSort();
                  const sortDir = header.column.getIsSorted();
                  return (
                    <th
                      key={header.id}
                      onClick={header.column.getToggleSortingHandler()}
                      style={{
                        padding: '12px 16px',
                        fontWeight: 700,
                        color: 'var(--secondary, #070642)',
                        cursor: isSortable ? 'pointer' : 'default',
                        userSelect: 'none',
                        whiteSpace: 'nowrap',
                      }}
                    >
                      <div style={{ display: 'flex', alignItems: 'center', gap: '6px' }}>
                        {flexRender(
                          header.column.columnDef.header,
                          header.getContext()
                        )}
                        {isSortable && (
                          <span style={{ fontSize: '11px', color: 'var(--text-muted, #64748b)' }}>
                            {sortDir === 'asc' ? '▲' : sortDir === 'desc' ? '▼' : '⇅'}
                          </span>
                        )}
                      </div>
                    </th>
                  );
                })}
              </tr>
            ))}
          </thead>
          <tbody>
            {table.getRowModel().rows.length > 0 ? (
              table.getRowModel().rows.map((row, index) => (
                <tr
                  key={row.id}
                  style={{
                    borderBottom: '1px solid var(--border-color, #e2e8f0)',
                    backgroundColor: 'var(--card-bg, #ffffff)',
                  }}
                  onMouseEnter={(e) => {
                    e.currentTarget.style.backgroundColor = 'var(--primary-light, #fef1fb)';
                  }}
                  onMouseLeave={(e) => {
                    e.currentTarget.style.backgroundColor = 'var(--card-bg, #ffffff)';
                  }}
                >
                  {row.getVisibleCells().map((cell) => (
                    <td
                      key={cell.id}
                      style={{
                        padding: '12px 16px',
                        color: 'var(--text-dark, #1a202c)',
                        lineHeight: 1.5,
                      }}
                    >
                      {flexRender(cell.column.columnDef.cell, cell.getContext())}
                    </td>
                  ))}
                </tr>
              ))
            ) : (
              <tr>
                <td
                  colSpan={columns.length}
                  style={{
                    padding: '24px',
                    textAlign: 'center',
                    color: 'var(--text-muted, #64748b)',
                  }}
                >
                  No matching entries found.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>

      {/* Pagination Footer */}
      {table.getPageCount() > 1 && (
        <div
          style={{
            padding: '12px 20px',
            borderTop: '1px solid var(--border-color, #e2e8f0)',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            fontSize: '12px',
            color: 'var(--text-muted, #64748b)',
            background: 'var(--card-bg, #ffffff)',
          }}
        >
          <div>
            Showing{' '}
            <strong style={{ color: 'var(--secondary, #070642)' }}>
              {table.getState().pagination.pageIndex * table.getState().pagination.pageSize + 1}
            </strong>{' '}
            to{' '}
            <strong style={{ color: 'var(--secondary, #070642)' }}>
              {Math.min(
                (table.getState().pagination.pageIndex + 1) *
                  table.getState().pagination.pageSize,
                data.length
              )}
            </strong>{' '}
            of <strong style={{ color: '#070642' }}>{data.length}</strong> entries
          </div>

          <div style={{ display: 'flex', gap: '8px' }}>
            <button
              onClick={() => table.previousPage()}
              disabled={!table.getCanPreviousPage()}
              style={{
                padding: '6px 12px',
                borderRadius: '6px',
                border: '1px solid #cbd5e1',
                background: table.getCanPreviousPage() ? '#ffffff' : '#f1f5f9',
                color: table.getCanPreviousPage() ? 'var(--secondary, #070642)' : '#94a3b8',
                cursor: table.getCanPreviousPage() ? 'pointer' : 'not-allowed',
                fontWeight: 600,
              }}
            >
              Previous
            </button>
            <span style={{ padding: '6px 8px', fontWeight: 600 }}>
              Page {table.getState().pagination.pageIndex + 1} of {table.getPageCount()}
            </span>
            <button
              onClick={() => table.nextPage()}
              disabled={!table.getCanNextPage()}
              style={{
                padding: '6px 12px',
                borderRadius: '6px',
                border: '1px solid #cbd5e1',
                background: table.getCanNextPage() ? '#ffffff' : '#f1f5f9',
                color: table.getCanNextPage() ? 'var(--secondary, #070642)' : '#94a3b8',
                cursor: table.getCanNextPage() ? 'pointer' : 'not-allowed',
                fontWeight: 600,
              }}
            >
              Next
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
