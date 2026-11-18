<?php
/**
 * Universal Admin - Database Abstraction Layer
 *
 * PDO wrapper for MySQL, PostgreSQL, and SQLite.
 * Compatible with PHP 7.4+.
 */

class Db {
    /** @var PDO|null */
    private $pdo = null;

    /** @var string */
    private $driver = 'mysql';

    public function connect($driver, $host, $user, $pass, $dbname, $port = null) {
        $this->driver = $driver;

        $portSuffix = ($port && in_array($driver, ['mysql', 'pgsql'])) ? ";port=$port" : '';
        $dsnMap = [
            'mysql'  => "mysql:host=$host;dbname=$dbname;charset=utf8mb4$portSuffix",
            'pgsql'  => "pgsql:host=$host;dbname=$dbname$portSuffix",
            'sqlite' => "sqlite:$dbname",
        ];

        if (!isset($dsnMap[$driver])) {
            throw new RuntimeException("Unsupported driver: $driver");
        }

        $options = [
            PDO::ATTR_ERRMODE            => PDO::ERRMODE_EXCEPTION,
            PDO::ATTR_DEFAULT_FETCH_MODE => PDO::FETCH_ASSOC,
            PDO::ATTR_EMULATE_PREPARES   => false,
        ];

        // MySQL: report matched rows (not changed rows) so rowCount() is consistent with other drivers
        if ($driver === 'mysql') {
            $options[PDO::MYSQL_ATTR_FOUND_ROWS] = true;
        }

        if ($driver === 'sqlite') {
            $this->pdo = new PDO($dsnMap[$driver], null, null, $options);
        } else {
            $this->pdo = new PDO($dsnMap[$driver], $user, $pass, $options);
        }

        if ($driver === 'mysql') {
            $this->pdo->exec("SET sql_mode = 'STRICT_TRANS_TABLES'");
        }
    }

    /** @return PDO */
    public function getPdo() {
        if ($this->pdo === null) {
            throw new RuntimeException('Not connected to database');
        }
        return $this->pdo;
    }

    /** @return string */
    public function getDriver() {
        return $this->driver;
    }

    // ---------------------------------------------------------------
    // Schema Introspection
    // ---------------------------------------------------------------

    /** @return string[] */
    public function tablesList() {
        switch ($this->driver) {
            case 'mysql':
                return $this->pdo->query("SHOW TABLES")->fetchAll(PDO::FETCH_COLUMN);
            case 'pgsql':
                return $this->pdo->query("SELECT tablename FROM pg_tables WHERE schemaname = 'public'")->fetchAll(PDO::FETCH_COLUMN);
            case 'sqlite':
                return $this->pdo->query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'")->fetchAll(PDO::FETCH_COLUMN);
            default:
                return [];
        }
    }

    /**
     * Get column definitions for a table.
     * @return array ['col_name' => ['type', 'nullable', 'default', 'auto_increment', 'primary', 'comment']]
     */
    public function fields($table) {
        $escaped = $this->escapeIdentifier($table);
        $columns = [];

        if ($this->driver === 'mysql') {
            $stmt = $this->pdo->query("SHOW FULL COLUMNS FROM $escaped");
            foreach ($stmt->fetchAll() as $row) {
                $columns[$row['Field']] = [
                    'type'           => $row['Type'],
                    'nullable'       => $row['Null'] === 'YES',
                    'default'        => $row['Default'],
                    'auto_increment' => strpos($row['Extra'], 'auto_increment') !== false,
                    'primary'        => $row['Key'] === 'PRI',
                    'comment'        => isset($row['Comment']) ? $row['Comment'] : '',
                ];
            }
        } elseif ($this->driver === 'pgsql') {
            $rawTable = trim($escaped, '"');
            $stmt = $this->pdo->prepare("
                SELECT c.column_name, c.data_type, c.is_nullable, c.column_default,
                       CASE WHEN tc.constraint_type = 'PRIMARY KEY' THEN true ELSE false END as is_primary
                FROM information_schema.columns c
                LEFT JOIN information_schema.key_column_usage kcu
                    ON c.table_name = kcu.table_name AND c.column_name = kcu.column_name
                LEFT JOIN information_schema.table_constraints tc
                    ON kcu.constraint_name = tc.constraint_name AND tc.constraint_type = 'PRIMARY KEY'
                WHERE c.table_name = ?
                ORDER BY c.ordinal_position
            ");
            $stmt->execute([$rawTable]);
            foreach ($stmt->fetchAll() as $row) {
                $columns[$row['column_name']] = [
                    'type'           => $row['data_type'],
                    'nullable'       => $row['is_nullable'] === 'YES',
                    'default'        => $row['column_default'],
                    'auto_increment' => $row['column_default'] !== null && strpos($row['column_default'], 'nextval') !== false,
                    'primary'        => (bool) $row['is_primary'],
                    'comment'        => '',
                ];
            }
        } elseif ($this->driver === 'sqlite') {
            $rawTable = trim($escaped, '`"');
            $stmt = $this->pdo->query("PRAGMA table_info(" . $this->pdo->quote($rawTable) . ")");
            foreach ($stmt->fetchAll() as $row) {
                $columns[$row['name']] = [
                    'type'           => $row['type'],
                    'nullable'       => !$row['notnull'],
                    'default'        => $row['dflt_value'],
                    'auto_increment' => $row['pk'] && strtoupper($row['type']) === 'INTEGER',
                    'primary'        => (bool) $row['pk'],
                    'comment'        => '',
                ];
            }
        }

        return $columns;
    }

    /**
     * Get foreign key relationships for a table.
     * @return array ['col_name' => ['table' => ..., 'column' => ...]]
     */
    public function foreignKeys($table) {
        $fks = [];
        $rawTable = trim($this->escapeIdentifier($table), '`"');

        if ($this->driver === 'mysql') {
            $stmt = $this->pdo->prepare("
                SELECT COLUMN_NAME, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME
                FROM INFORMATION_SCHEMA.KEY_COLUMN_USAGE
                WHERE TABLE_SCHEMA = DATABASE()
                  AND TABLE_NAME = ?
                  AND REFERENCED_TABLE_NAME IS NOT NULL
            ");
            $stmt->execute([$rawTable]);
            foreach ($stmt->fetchAll() as $row) {
                $fks[$row['COLUMN_NAME']] = [
                    'table'  => $row['REFERENCED_TABLE_NAME'],
                    'column' => $row['REFERENCED_COLUMN_NAME'],
                ];
            }
        } elseif ($this->driver === 'pgsql') {
            $stmt = $this->pdo->prepare("
                SELECT kcu.column_name, ccu.table_name AS foreign_table, ccu.column_name AS foreign_column
                FROM information_schema.table_constraints tc
                JOIN information_schema.key_column_usage kcu ON tc.constraint_name = kcu.constraint_name
                JOIN information_schema.constraint_column_usage ccu ON tc.constraint_name = ccu.constraint_name
                WHERE tc.constraint_type = 'FOREIGN KEY' AND tc.table_name = ?
            ");
            $stmt->execute([$rawTable]);
            foreach ($stmt->fetchAll() as $row) {
                $fks[$row['column_name']] = [
                    'table'  => $row['foreign_table'],
                    'column' => $row['foreign_column'],
                ];
            }
        } elseif ($this->driver === 'sqlite') {
            $stmt = $this->pdo->query("PRAGMA foreign_key_list(" . $this->pdo->quote($rawTable) . ")");
            foreach ($stmt->fetchAll() as $row) {
                $fks[$row['from']] = [
                    'table'  => $row['table'],
                    'column' => $row['to'],
                ];
            }
        }

        return $fks;
    }

    /**
     * Get enum values for a column (MySQL only).
     * @return string[]
     */
    public function enumValues($table, $column) {
        if ($this->driver !== 'mysql') {
            return [];
        }

        $rawTable = trim($this->escapeIdentifier($table), '`"');
        $stmt = $this->pdo->prepare("
            SELECT COLUMN_TYPE FROM INFORMATION_SCHEMA.COLUMNS
            WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?
        ");
        $stmt->execute([$rawTable, $column]);
        $row = $stmt->fetch();

        if ($row && preg_match("/^enum\((.+)\)$/i", $row['COLUMN_TYPE'], $matches)) {
            preg_match_all("/'([^']+)'/", $matches[1], $values);
            return $values[1];
        }

        return [];
    }

    // ---------------------------------------------------------------
    // CRUD Operations
    // ---------------------------------------------------------------

    /**
     * @return array ['rows' => [...], 'total' => int]
     */
    public function listRecords($table, $columns, $where = [], $joins = [], $orderBy = null, $limit = 50, $offset = 0) {
        $escapedTable = $this->escapeIdentifier($table);

        $selectParts = [];
        foreach ($columns as $col) {
            $selectParts[] = $escapedTable . '.' . $this->escapeIdentifier($col);
        }
        foreach ($joins as $join) {
            foreach (isset($join['selectAs']) ? $join['selectAs'] : [] as $alias => $expr) {
                $selectParts[] = "$expr AS " . $this->escapeIdentifier($alias);
            }
        }

        $joinSql = '';
        foreach ($joins as $join) {
            $joinSql .= ' ' . $join['sql'];
        }

        $whereSql = '';
        $params = [];
        if (!empty($where)) {
            $clauses = [];
            foreach ($where as $w) {
                $clauses[] = $w['sql'];
                $params = array_merge($params, $w['params']);
            }
            $whereSql = ' WHERE ' . implode(' AND ', $clauses);
        }

        $countStmt = $this->pdo->prepare("SELECT COUNT(*) FROM $escapedTable $joinSql $whereSql");
        $countStmt->execute($params);
        $total = (int) $countStmt->fetchColumn();

        $orderSql = $orderBy ? " ORDER BY $orderBy" : '';
        $sql = "SELECT " . implode(', ', $selectParts) . " FROM $escapedTable $joinSql $whereSql $orderSql LIMIT $limit OFFSET $offset";
        $stmt = $this->pdo->prepare($sql);
        $stmt->execute($params);

        return ['rows' => $stmt->fetchAll(), 'total' => $total];
    }

    /** @return array|null */
    public function detail($table, $columns, $pkColumn, $id, $joins = []) {
        $escapedTable = $this->escapeIdentifier($table);

        $selectParts = [];
        foreach ($columns as $col) {
            $selectParts[] = $escapedTable . '.' . $this->escapeIdentifier($col);
        }
        foreach ($joins as $join) {
            foreach (isset($join['selectAs']) ? $join['selectAs'] : [] as $alias => $expr) {
                $selectParts[] = "$expr AS " . $this->escapeIdentifier($alias);
            }
        }

        $joinSql = '';
        foreach ($joins as $join) {
            $joinSql .= ' ' . $join['sql'];
        }

        $sql = "SELECT " . implode(', ', $selectParts) . " FROM $escapedTable $joinSql WHERE $escapedTable." . $this->escapeIdentifier($pkColumn) . " = ? LIMIT 1";
        $stmt = $this->pdo->prepare($sql);
        $stmt->execute([$id]);

        return $stmt->fetch() ?: null;
    }

    /** @return string|false Last insert ID */
    public function insert($table, $data) {
        $escapedTable = $this->escapeIdentifier($table);
        $cols = [];
        $placeholders = [];
        $values = [];

        foreach ($data as $col => $val) {
            $cols[] = $this->escapeIdentifier($col);
            $placeholders[] = '?';
            $values[] = $val;
        }

        $this->pdo->prepare("INSERT INTO $escapedTable (" . implode(', ', $cols) . ") VALUES (" . implode(', ', $placeholders) . ")")->execute($values);
        return $this->pdo->lastInsertId();
    }

    /** @return int Affected rows */
    public function update($table, $data, $pkColumn, $id) {
        $escapedTable = $this->escapeIdentifier($table);
        $setParts = [];
        $values = [];

        foreach ($data as $col => $val) {
            $setParts[] = $this->escapeIdentifier($col) . ' = ?';
            $values[] = $val;
        }
        $values[] = $id;

        $stmt = $this->pdo->prepare("UPDATE $escapedTable SET " . implode(', ', $setParts) . " WHERE " . $this->escapeIdentifier($pkColumn) . " = ?");
        $stmt->execute($values);
        return $stmt->rowCount();
    }

    /** @return int Affected rows */
    public function delete($table, $pkColumn, $id) {
        $stmt = $this->pdo->prepare("DELETE FROM " . $this->escapeIdentifier($table) . " WHERE " . $this->escapeIdentifier($pkColumn) . " = ?");
        $stmt->execute([$id]);
        return $stmt->rowCount();
    }

    /** @return int Affected rows */
    public function bulkUpdate($table, $field, $value, $pkColumn, $ids) {
        if (empty($ids)) return 0;

        $escapedTable = $this->escapeIdentifier($table);
        $placeholders = implode(', ', array_fill(0, count($ids), '?'));
        $stmt = $this->pdo->prepare("UPDATE $escapedTable SET " . $this->escapeIdentifier($field) . " = ? WHERE " . $this->escapeIdentifier($pkColumn) . " IN ($placeholders)");
        $stmt->execute(array_merge([$value], $ids));
        return $stmt->rowCount();
    }

    /** @return bool */
    public function foreignKeyExists($table, $column, $value) {
        $stmt = $this->pdo->prepare("SELECT 1 FROM " . $this->escapeIdentifier($table) . " WHERE " . $this->escapeIdentifier($column) . " = ? LIMIT 1");
        $stmt->execute([$value]);
        return (bool) $stmt->fetch();
    }

    /** @return array [['value' => ..., 'label' => ...], ...] */
    public function allRows($table, $idColumn, $displayColumn) {
        $sql = "SELECT " . $this->escapeIdentifier($idColumn) . " AS value, " .
               $this->escapeIdentifier($displayColumn) . " AS label FROM " .
               $this->escapeIdentifier($table) .
               " ORDER BY " . $this->escapeIdentifier($displayColumn) . " ASC";
        return $this->pdo->query($sql)->fetchAll();
    }

    // ---------------------------------------------------------------
    // Helpers
    // ---------------------------------------------------------------

    /** Escape a table/column identifier (prevents SQL injection in names). */
    public function escapeIdentifier($name) {
        $name = preg_replace('/[^a-zA-Z0-9_]/', '', $name);
        return $this->driver === 'pgsql' ? "\"$name\"" : "`$name`";
    }

    /**
     * Map a raw DB type string to a Universal Admin field type.
     * @return string 'string'|'int'|'bool'|'date'|'text'|'enum'
     */
    public function mapType($rawType) {
        $t = strtolower($rawType);
        if (preg_match('/^(tinyint\(1\)|boolean|bool)/', $t))  return 'bool';
        if (preg_match('/^(int|integer|smallint|mediumint|bigint|tinyint|serial)/', $t)) return 'int';
        if (preg_match('/^(date|datetime|timestamp|time|year)/', $t)) return 'date';
        if (preg_match('/^(text|mediumtext|longtext|clob)/', $t))     return 'text';
        if (preg_match('/^enum/', $t))                                return 'enum';
        return 'string';
    }
}

// ---------------------------------------------------------------
// Global instance + shorthand functions used by core.php
// ---------------------------------------------------------------

$GLOBALS['db'] = new Db();

function db_connect($driver, $host, $user, $pass, $dbname, $port = null) {
    $GLOBALS['db']->connect($driver, $host, $user, $pass, $dbname, $port);
}

function db_list($table, $columns, $where = [], $joins = [], $orderBy = null, $limit = 50, $offset = 0) {
    return $GLOBALS['db']->listRecords($table, $columns, $where, $joins, $orderBy, $limit, $offset);
}

function db_detail($table, $columns, $pkColumn, $id, $joins = []) {
    return $GLOBALS['db']->detail($table, $columns, $pkColumn, $id, $joins);
}

function db_insert($table, $data) {
    return $GLOBALS['db']->insert($table, $data);
}

function db_update($table, $data, $pkColumn, $id) {
    return $GLOBALS['db']->update($table, $data, $pkColumn, $id);
}

function db_delete($table, $pkColumn, $id) {
    return $GLOBALS['db']->delete($table, $pkColumn, $id);
}
