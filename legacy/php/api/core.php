<?php
/**
 * Universal Admin - API Business Logic
 *
 * Pure functions: validation, schema resolution, filter building, request handlers.
 * No HTTP I/O - safely included by both api.php and test.php.
 * Compatible with PHP 7.4+.
 */

// ===============================================================
// Exception classes
// ===============================================================

class ValidationException extends RuntimeException {}
class PermissionException extends RuntimeException {}
class NotFoundException extends RuntimeException {}

// ===============================================================
// Helpers
// ===============================================================

/**
 * Check if an array is a sequential list (not associative).
 * Polyfill for PHP 8.1's array_is_list().
 * @param array $arr
 * @return bool
 */
function ua_array_is_list($arr) {
    if ($arr === []) return true;
    return array_keys($arr) === range(0, count($arr) - 1);
}

// ===============================================================
// Validation helpers
// ===============================================================

/**
 * Get the resolved column definitions for a table (excluding hidden columns).
 * @param string $table
 * @param array  $config
 * @return array
 */
function resolveColumns($table, $config) {
    $tableDef = $config['tables'][$table];
    $rawColumns = isset($tableDef['columns']) ? $tableDef['columns'] : [];
    $core = $GLOBALS['db'];

    $dbFields = $core->fields($table);
    $dbForeignKeys = $core->foreignKeys($table);

    $resolved = [];
    foreach ($rawColumns as $name => $def) {
        if ($def === false) {
            continue;
        }
        if ($def === true) {
            $def = [];
        }
        if (!is_array($def)) {
            $def = [];
        }

        $dbField = isset($dbFields[$name]) ? $dbFields[$name] : null;

        if (!isset($def['type'])) {
            if (isset($dbForeignKeys[$name])) {
                $def['type'] = 'small_fk';
            } elseif ($dbField) {
                $def['type'] = $core->mapType($dbField['type']);
            } else {
                $def['type'] = 'string';
            }
        }

        if (!isset($def['required'])) {
            if ($dbField) {
                $def['required'] = !$dbField['nullable'] && !$dbField['auto_increment'] && $dbField['default'] === null;
            } else {
                $def['required'] = false;
            }
        }

        if (!isset($def['readonly'])) {
            $def['readonly'] = false;
        }

        if (in_array($def['type'], ['small_fk', 'large_fk']) && !isset($def['reference'])) {
            if (isset($dbForeignKeys[$name])) {
                $fk = $dbForeignKeys[$name];
                $def['reference'] = $fk['table'] . '.' . $fk['column'];
            }
        }

        if (in_array($def['type'], ['small_fk', 'large_fk']) && !isset($def['display']) && isset($def['reference'])) {
            $refParts = explode('.', $def['reference']);
            $refTable = $refParts[0];
            if (isset($config['tables'][$refTable])) {
                $refColsDefs = isset($config['tables'][$refTable]['columns']) ? $config['tables'][$refTable]['columns'] : [];
                $refCols = [];
                foreach ($refColsDefs as $k => $v) {
                    if ($v !== false) {
                        $refCols[] = $k;
                    }
                }
                if (count($refCols) >= 2) {
                    $def['display'] = $refTable . '.' . $refCols[1];
                }
            }
        }

        if ($def['type'] === 'enum' && !isset($def['options'])) {
            $def['options'] = $core->enumValues($table, $name);
        }

        $resolved[$name] = $def;
    }

    return $resolved;
}

/**
 * @param string $table
 * @param array  $config
 * @return string[]
 */
function getVisibleColumnNames($table, $config) {
    return array_keys(resolveColumns($table, $config));
}

/**
 * @param string $table
 * @param array  $config
 */
function validateTable($table, $config) {
    if (!isset($config['tables'][$table])) {
        throw new NotFoundException('Table not found');
    }
}

/**
 * @param string $table
 * @param string $action
 * @param array  $config
 */
function validatePermission($table, $action, $config) {
    $defaultPerms = ['create' => true, 'read' => true, 'update' => true, 'delete' => true];
    $permissions = isset($config['tables'][$table]['permissions']) ? $config['tables'][$table]['permissions'] : $defaultPerms;

    $permissionMap = [
        'list' => 'read', 'detail' => 'read', 'create' => 'create',
        'update' => 'update', 'delete' => 'delete', 'bulk_update' => 'update',
    ];

    $needed = isset($permissionMap[$action]) ? $permissionMap[$action] : null;
    if ($needed) {
        $allowed = isset($permissions[$needed]) ? $permissions[$needed] : true;
        if (!$allowed) {
            throw new PermissionException('Permission denied');
        }
    }
}

/**
 * @param array  $data
 * @param string $table
 * @param array  $config
 */
function validateColumns($data, $table, $config) {
    $allowedColumns = getVisibleColumnNames($table, $config);

    foreach (array_keys($data) as $column) {
        if (!in_array($column, $allowedColumns, true)) {
            throw new ValidationException("Invalid column: $column");
        }
    }
}

/**
 * @param array  $data
 * @param string $table
 * @param array  $config
 * @return array
 */
function stripReadonlyFields($data, $table, $config) {
    $columns = resolveColumns($table, $config);

    foreach ($data as $column => $value) {
        if (isset($columns[$column]['readonly']) && $columns[$column]['readonly']) {
            unset($data[$column]);
        }
    }

    return $data;
}

/**
 * @param array  $data
 * @param string $table
 * @param array  $config
 * @param bool   $isCreate
 */
function validateData($data, $table, $config, $isCreate = false) {
    $columns = resolveColumns($table, $config);
    $core = $GLOBALS['db'];

    foreach ($columns as $name => $def) {
        if ($isCreate && (isset($def['required']) && $def['required'])) {
            if (!isset($data[$name]) || $data[$name] === '') {
                throw new ValidationException("Validation failed: $name is required");
            }
        }

        if (isset($data[$name]) && $data[$name] !== null) {
            $value = $data[$name];
            $type = isset($def['type']) ? $def['type'] : 'string';

            switch ($type) {
                case 'int':
                    if (!is_numeric($value)) {
                        throw new ValidationException("Validation failed: $name must be a number");
                    }
                    break;
                case 'bool':
                    if (!is_bool($value) && !in_array($value, [0, 1, '0', '1', true, false], true)) {
                        throw new ValidationException("Validation failed: $name must be boolean");
                    }
                    break;
                case 'enum':
                    $options = isset($def['options']) ? $def['options'] : [];
                    $validValues = [];
                    if (is_array($options)) {
                        if (ua_array_is_list($options)) {
                            $validValues = $options;
                        } else {
                            $validValues = array_keys($options);
                        }
                    }
                    if (!empty($validValues) && !in_array($value, $validValues, false)) {
                        throw new ValidationException("Validation failed: $name has invalid value");
                    }
                    break;
                case 'small_fk':
                case 'large_fk':
                    if (isset($def['reference'])) {
                        $parts = explode('.', $def['reference']);
                        $refTable = $parts[0];
                        $refColumn = $parts[1];
                        if (!$core->foreignKeyExists($refTable, $refColumn, $value)) {
                            throw new ValidationException("Invalid reference for field $name");
                        }
                    }
                    break;
            }
        }
    }
}

/**
 * @param string $table
 * @return string
 */
function getPrimaryKey($table) {
    $core = $GLOBALS['db'];
    $fields = $core->fields($table);
    foreach ($fields as $name => $field) {
        if (isset($field['primary']) && $field['primary']) {
            return $name;
        }
    }
    return 'id';
}

// ===============================================================
// FK join builder
// ===============================================================

/**
 * @param string $table
 * @param array  $columns
 * @param array  $config
 * @return array
 */
function buildFkJoins($table, $columns, $config) {
    $joins = [];
    $core = $GLOBALS['db'];

    foreach ($columns as $colName => $colDef) {
        $type = isset($colDef['type']) ? $colDef['type'] : '';
        if (!in_array($type, ['small_fk', 'large_fk'])) {
            continue;
        }
        if (!isset($colDef['reference']) || !isset($colDef['display'])) {
            continue;
        }

        $refParts = explode('.', $colDef['reference']);
        $refTable = $refParts[0];
        $refColumn = $refParts[1];

        $displayParts = explode('.', $colDef['display']);
        $displayColumn = $displayParts[1];

        $escapedRefTable = $core->escapeIdentifier($refTable);
        $alias = '__fk_' . $colName;
        $escapedAlias = $core->escapeIdentifier($alias);
        $escapedTable = $core->escapeIdentifier($table);

        $joins[] = [
            'sql' => "LEFT JOIN $escapedRefTable AS $escapedAlias ON $escapedTable." . $core->escapeIdentifier($colName) . " = $escapedAlias." . $core->escapeIdentifier($refColumn),
            'selectAs' => [
                '__display_' . $colName => "$escapedAlias." . $core->escapeIdentifier($displayColumn),
            ],
            'column' => $colName,
        ];
    }

    return $joins;
}

/**
 * @param array $row
 * @param array $joins
 * @return array
 */
function applyFkDisplayValues($row, $joins) {
    foreach ($joins as $join) {
        $colName = $join['column'];
        $displayKey = '__display_' . $colName;
        if (array_key_exists($displayKey, $row)) {
            $row[$colName] = $row[$displayKey];
            unset($row[$displayKey]);
        }
    }
    return $row;
}

// ===============================================================
// Filter builder
// ===============================================================

/**
 * @param array  $filters
 * @param string $table
 * @param array  $config
 * @return array
 */
function buildFilters($filters, $table, $config) {
    $columns = resolveColumns($table, $config);
    $core = $GLOBALS['db'];
    $escapedTable = $core->escapeIdentifier($table);
    $where = [];

    foreach ($filters as $colName => $filterValue) {
        if (!isset($columns[$colName])) {
            continue;
        }

        $colDef = $columns[$colName];
        $type = isset($colDef['type']) ? $colDef['type'] : 'string';
        $escapedCol = $escapedTable . '.' . $core->escapeIdentifier($colName);

        switch ($type) {
            case 'string':
            case 'text':
                if (is_string($filterValue) && $filterValue !== '') {
                    $likeOp = $core->getDriver() === 'pgsql' ? 'ILIKE' : 'LIKE';
                    $where[] = ['sql' => "$escapedCol $likeOp ?", 'params' => ["%$filterValue%"]];
                }
                break;
            case 'int':
                if (is_array($filterValue)) {
                    if (isset($filterValue['min']) && is_numeric($filterValue['min'])) {
                        $where[] = ['sql' => "$escapedCol >= ?", 'params' => [$filterValue['min']]];
                    }
                    if (isset($filterValue['max']) && is_numeric($filterValue['max'])) {
                        $where[] = ['sql' => "$escapedCol <= ?", 'params' => [$filterValue['max']]];
                    }
                }
                break;
            case 'date':
                if (is_array($filterValue)) {
                    if (isset($filterValue['from']) && $filterValue['from'] !== '') {
                        $where[] = ['sql' => "$escapedCol >= ?", 'params' => [$filterValue['from']]];
                    }
                    if (isset($filterValue['to']) && $filterValue['to'] !== '') {
                        $where[] = ['sql' => "$escapedCol <= ?", 'params' => [$filterValue['to']]];
                    }
                }
                break;
            case 'enum':
            case 'small_fk':
            case 'large_fk':
                if (is_array($filterValue) && !empty($filterValue)) {
                    $placeholders = implode(', ', array_fill(0, count($filterValue), '?'));
                    $where[] = ['sql' => "$escapedCol IN ($placeholders)", 'params' => array_values($filterValue)];
                }
                break;
            case 'bool':
                if ($filterValue === true || $filterValue === 1 || $filterValue === '1') {
                    $where[] = ['sql' => "$escapedCol = ?", 'params' => [1]];
                } elseif ($filterValue === false || $filterValue === 0 || $filterValue === '0') {
                    $where[] = ['sql' => "$escapedCol = ?", 'params' => [0]];
                }
                break;
        }
    }

    return $where;
}

// ===============================================================
// Action handlers
// ===============================================================

/**
 * @param array $config
 * @return array
 */
function handleSchema($config) {
    $core = $GLOBALS['db'];
    $data = [];

    foreach ($config['tables'] as $tableName => $tableDef) {
        $columns = resolveColumns($tableName, $config);

        $columnResponse = [];
        foreach ($columns as $colName => $colDef) {
            $entry = [
                'type'     => $colDef['type'],
                'required' => isset($colDef['required']) ? $colDef['required'] : false,
                'readonly' => isset($colDef['readonly']) ? $colDef['readonly'] : false,
            ];

            if (isset($colDef['reference'])) $entry['reference'] = $colDef['reference'];
            if (isset($colDef['display']))   $entry['display'] = $colDef['display'];
            if (isset($colDef['label']))     $entry['label'] = $colDef['label'];

            if ($colDef['type'] === 'enum' && isset($colDef['options'])) {
                $options = $colDef['options'];
                if (is_array($options)) {
                    if (ua_array_is_list($options)) {
                        $mapped = [];
                        foreach ($options as $v) {
                            $mapped[] = ['value' => $v, 'label' => $v];
                        }
                        $entry['options'] = $mapped;
                    } else {
                        $mapped = [];
                        foreach ($options as $k => $v) {
                            $mapped[] = ['value' => $k, 'label' => $v];
                        }
                        $entry['options'] = $mapped;
                    }
                }
            }

            if ($colDef['type'] === 'small_fk' && isset($colDef['reference']) && isset($colDef['display'])) {
                $refParts = explode('.', $colDef['reference']);
                $displayParts = explode('.', $colDef['display']);
                try {
                    $entry['options'] = $core->allRows($refParts[0], $refParts[1], $displayParts[1]);
                } catch (Throwable $e) {
                    $entry['options'] = [];
                }
            }

            $columnResponse[$colName] = $entry;
        }

        $defaultPerms = ['create' => true, 'read' => true, 'update' => true, 'delete' => true];
        $permissions = isset($tableDef['permissions']) ? $tableDef['permissions'] : $defaultPerms;

        $bulkUpdates = [];
        if (isset($tableDef['bulk_updates'])) {
            foreach ($tableDef['bulk_updates'] as $field => $values) {
                if ($values === 'small_fk') {
                    $colDef = isset($columns[$field]) ? $columns[$field] : null;
                    if ($colDef && isset($colDef['reference']) && isset($colDef['display'])) {
                        $refParts = explode('.', $colDef['reference']);
                        $displayParts = explode('.', $colDef['display']);
                        try {
                            $bulkUpdates[$field] = $core->allRows($refParts[0], $refParts[1], $displayParts[1]);
                        } catch (Throwable $e) {
                            $bulkUpdates[$field] = [];
                        }
                    }
                } elseif (is_array($values)) {
                    $bulkUpdates[$field] = $values;
                }
            }
        }

        $tableResponse = [
            'columns'     => $columnResponse,
            'permissions' => $permissions,
        ];

        if (isset($tableDef['label'])) $tableResponse['label'] = $tableDef['label'];
        if (!empty($bulkUpdates))       $tableResponse['bulk_updates'] = $bulkUpdates;

        $data[$tableName] = $tableResponse;
    }

    $appName = isset($config['app_name']) ? (string) $config['app_name'] : 'Universal Admin';
    return ['success' => true, 'data' => $data, 'app_name' => $appName];
}

/**
 * @param array $request
 * @param array $config
 * @return array
 */
function handleList($request, $config) {
    $table = isset($request['table']) ? $request['table'] : '';
    validateTable($table, $config);
    validatePermission($table, 'list', $config);

    $page = max(1, (int) (isset($request['page']) ? $request['page'] : 1));
    $perPage = (int) (isset($request['per_page']) ? $request['per_page'] : 50);
    if ($perPage > 1000) {
        throw new ValidationException('per_page cannot exceed 1000');
    }
    if ($perPage < 1) {
        $perPage = 50;
    }

    $columns = resolveColumns($table, $config);
    $columnNames = array_keys($columns);
    $offset = ($page - 1) * $perPage;

    $filters = isset($request['filters']) ? $request['filters'] : [];
    $where = buildFilters($filters, $table, $config);
    $joins = buildFkJoins($table, $columns, $config);

    $orderBy = null;
    if (isset($request['sort']['column'])) {
        $sortCol = $request['sort']['column'];
        $sortDir = strtoupper(isset($request['sort']['direction']) ? $request['sort']['direction'] : 'ASC');
        if (in_array($sortCol, $columnNames, true) && in_array($sortDir, ['ASC', 'DESC'])) {
            $core = $GLOBALS['db'];
            $orderBy = $core->escapeIdentifier($table) . '.' . $core->escapeIdentifier($sortCol) . ' ' . $sortDir;
        }
    }

    $result = db_list($table, $columnNames, $where, $joins, $orderBy, $perPage, $offset);
    $rows = array_map(function ($row) use ($joins) {
        return applyFkDisplayValues($row, $joins);
    }, $result['rows']);

    $total = $result['total'];
    $totalPages = (int) ceil($total / $perPage);

    return [
        'success' => true,
        'data' => $rows,
        'meta' => [
            'total' => $total, 'page' => $page,
            'per_page' => $perPage, 'total_pages' => $totalPages,
        ],
    ];
}

/**
 * @param array $request
 * @param array $config
 * @return array
 */
function handleDetail($request, $config) {
    $table = isset($request['table']) ? $request['table'] : '';
    $id = isset($request['id']) ? $request['id'] : null;

    validateTable($table, $config);
    validatePermission($table, 'detail', $config);

    if ($id === null) {
        throw new ValidationException('id is required');
    }

    $columns = resolveColumns($table, $config);
    $columnNames = array_keys($columns);
    $pk = getPrimaryKey($table);
    $joins = buildFkJoins($table, $columns, $config);

    $row = db_detail($table, $columnNames, $pk, $id, $joins);
    if ($row === null) {
        throw new NotFoundException('Record not found');
    }

    $row = applyFkDisplayValues($row, $joins);
    return ['success' => true, 'data' => $row];
}

/**
 * @param array $request
 * @param array $config
 * @return array
 */
function handleCreate($request, $config) {
    $table = isset($request['table']) ? $request['table'] : '';
    $data = isset($request['data']) ? $request['data'] : [];

    validateTable($table, $config);
    validatePermission($table, 'create', $config);
    validateColumns($data, $table, $config);

    $data = stripReadonlyFields($data, $table, $config);
    validateData($data, $table, $config, true);

    if (empty($data)) {
        throw new ValidationException('No writable fields provided');
    }

    $insertedId = db_insert($table, $data);

    $columns = resolveColumns($table, $config);
    $columnNames = array_keys($columns);
    $pk = getPrimaryKey($table);
    $joins = buildFkJoins($table, $columns, $config);

    $row = db_detail($table, $columnNames, $pk, $insertedId, $joins);
    if ($row) {
        $row = applyFkDisplayValues($row, $joins);
    }

    return ['success' => true, 'data' => $row ? $row : ['id' => $insertedId]];
}

/**
 * @param array $request
 * @param array $config
 * @return array
 */
function handleUpdate($request, $config) {
    $table = isset($request['table']) ? $request['table'] : '';
    $id = isset($request['id']) ? $request['id'] : null;
    $data = isset($request['data']) ? $request['data'] : [];

    validateTable($table, $config);
    validatePermission($table, 'update', $config);

    if ($id === null) {
        throw new ValidationException('id is required');
    }

    validateColumns($data, $table, $config);
    $data = stripReadonlyFields($data, $table, $config);
    validateData($data, $table, $config, false);

    if (empty($data)) {
        throw new ValidationException('No writable fields provided');
    }

    $pk = getPrimaryKey($table);
    $existing = db_detail($table, [$pk], $pk, $id);
    if ($existing === null) {
        throw new NotFoundException('Record not found');
    }

    db_update($table, $data, $pk, $id);

    $columns = resolveColumns($table, $config);
    $columnNames = array_keys($columns);
    $joins = buildFkJoins($table, $columns, $config);

    $row = db_detail($table, $columnNames, $pk, $id, $joins);
    if ($row) {
        $row = applyFkDisplayValues($row, $joins);
    }

    return ['success' => true, 'data' => $row];
}

/**
 * @param array $request
 * @param array $config
 * @return array
 */
function handleDelete($request, $config) {
    $table = isset($request['table']) ? $request['table'] : '';
    $id = isset($request['id']) ? $request['id'] : null;

    validateTable($table, $config);
    validatePermission($table, 'delete', $config);

    if ($id === null) {
        throw new ValidationException('id is required');
    }

    $pk = getPrimaryKey($table);
    $existing = db_detail($table, [$pk], $pk, $id);
    if ($existing === null) {
        throw new NotFoundException('Record not found');
    }

    db_delete($table, $pk, $id);
    return ['success' => true];
}

/**
 * @param array $request
 * @param array $config
 * @return array
 */
function handleBulkUpdate($request, $config) {
    $table = isset($request['table']) ? $request['table'] : '';
    $ids = isset($request['ids']) ? $request['ids'] : [];
    $field = isset($request['field']) ? $request['field'] : '';
    $value = isset($request['value']) ? $request['value'] : null;

    validateTable($table, $config);
    validatePermission($table, 'bulk_update', $config);

    $tableDef = $config['tables'][$table];
    $bulkUpdates = isset($tableDef['bulk_updates']) ? $tableDef['bulk_updates'] : [];

    if (!isset($bulkUpdates[$field])) {
        throw new ValidationException('Bulk update not allowed for this field');
    }

    $allowedValues = $bulkUpdates[$field];
    if ($allowedValues !== 'small_fk') {
        if (is_array($allowedValues) && !in_array($value, $allowedValues, false)) {
            throw new ValidationException("Invalid value for bulk update field $field");
        }
    }

    if (!is_array($ids) || empty($ids)) {
        throw new ValidationException('ids must be a non-empty array');
    }

    $ids = array_values($ids);
    $pk = getPrimaryKey($table);
    $core = $GLOBALS['db'];
    $affected = $core->bulkUpdate($table, $field, $value, $pk, $ids);

    return ['success' => true, 'affected' => $affected];
}
