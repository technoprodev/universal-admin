// A small shop as the server would describe it. fixtures.test.js checks each
// piece against the API contract, so components are tested on real shapes.

const col = (name, label, type, extra = {}) => ({
  name,
  label,
  type,
  widget: { string: 'text', text: 'textarea', int: 'number', decimal: 'number', bool: 'toggle', date: 'date', datetime: 'datetime', enum: 'select', relation: 'relation' }[type],
  filter: { string: 'contains', text: 'contains', int: 'range', decimal: 'range', bool: 'equals', date: 'range', datetime: 'range', enum: 'in', relation: 'in' }[type],
  required: false,
  readonly: false,
  nullable: true,
  ...extra,
})

export const outletColumn = col('outlet_id', 'Outlet', 'relation', { relation: { table: 'outlets', key: 'id', display: 'name' } })
export const statusColumn = col('status', 'Status', 'enum', {
  nullable: false,
  options: [
    { value: 'active', label: 'Active' },
    { value: 'banned', label: 'Banned' },
  ],
})
export const roleColumn = col('role', 'Role', 'enum', {
  options: [
    { value: 1, label: 'Admin' },
    { value: 2, label: 'Staff' },
  ],
})

export const customers = {
  name: 'customers',
  label: 'Customers',
  primary_key: 'id',
  display: 'email',
  columns: [
    col('id', 'ID', 'int', { readonly: true, nullable: false }),
    col('email', 'Email', 'string', { required: true, nullable: false }),
    outletColumn,
    statusColumn,
    roleColumn,
    col('vip', 'Vip', 'bool', { nullable: false }),
    col('total', 'Total', 'decimal'),
    col('joined_on', 'Joined on', 'date'),
    col('seen_at', 'Seen at', 'datetime'),
    col('notes', 'Notes', 'text'),
  ],
  list_columns: ['id', 'email', 'outlet_id', 'status', 'vip'],
  sort: { column: 'id', desc: true },
  permissions: { create: true, read: true, update: true, delete: true },
  bulk_edit: ['status', 'outlet_id'],
  import: false,
  empty: false,
  related: [{ table: 'orders', via: 'customer_id', label: 'Orders' }],
  linking: false,
  name_from: [],
}

export const outlets = {
  name: 'outlets',
  label: 'Outlets',
  primary_key: 'id',
  display: 'name',
  columns: [col('id', 'ID', 'int', { readonly: true, nullable: false }), col('name', 'Name', 'string', { required: true, nullable: false })],
  list_columns: ['id', 'name'],
  sort: { column: 'id', desc: true },
  permissions: { create: true, read: true, update: true, delete: true },
  bulk_edit: [],
  import: false,
  empty: false,
  related: [{ table: 'customers', via: 'outlet_id', label: 'Customers' }],
  linking: false,
  name_from: [],
}

export const model = {
  people: false,
  processes: false,
  tables: [customers, outlets],
  views: [
    {
      name: 'sales',
      label: 'Sales',
      table: 'orders',
      group_by: null,
      columns: [{ key: 'outlets.city', label: 'Outlet city', table: 'outlets', column: 'city', path: ['orders.customer_id', 'customers.outlet_id'], type: 'string' }],
    },
  ],
}

export const customerRows = {
  rows: [
    { id: 1, values: { id: 1, email: 'ana@x.com', outlet_id: 1, status: 'active', vip: true }, labels: { outlet_id: 'Downtown' } },
    { id: 3, values: { id: 3, email: 'cici@x.com', outlet_id: null, status: 'banned', vip: false } },
  ],
  total: 2,
  page: 1,
  per_page: 50,
}

export const outletOptions = {
  options: [
    { value: 2, label: 'Airport' },
    { value: 1, label: 'Downtown' },
    { value: 3, label: 'Harbor' },
  ],
  more: false,
}
