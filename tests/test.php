<?php
/**
 * Universal Admin - Test Suite
 *
 * Usage: php tests/test.php [sqlite|mysql|pgsql] [host] [port] [user] [pass] [dbname]
 *
 * Or via the runner: ./tests/run-tests.sh
 * Compatible with PHP 7.4+.
 */

// ---------------------------------------------------------------
// CLI args
// ---------------------------------------------------------------

$driver = isset($argv[1]) ? $argv[1] : 'sqlite';
$host   = isset($argv[2]) ? $argv[2] : '127.0.0.1';
$port   = isset($argv[3]) ? (int) $argv[3] : ($driver === 'mysql' ? 3307 : 5433);
$user   = isset($argv[4]) ? $argv[4] : ($driver === 'mysql' ? 'root' : 'postgres');
$pass   = isset($argv[5]) ? $argv[5] : 'testpass';
$dbname = isset($argv[6]) ? $argv[6] : ($driver === 'sqlite' ? ':memory:' : 'ua_test');

echo "Driver: $driver\n";

// ---------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------

$testResults = ['pass' => 0, 'fail' => 0, 'errors' => []];

function test($name, $fn) {
    global $testResults;
    try {
        $fn();
        $testResults['pass']++;
        echo "  PASS  $name\n";
    } catch (Throwable $e) {
        $testResults['fail']++;
        $testResults['errors'][] = "$name: " . $e->getMessage() . " at " . $e->getFile() . ':' . $e->getLine();
        echo "  FAIL  $name\n";
        echo "        " . $e->getMessage() . "\n";
    }
}

function assertEq($expected, $actual, $msg = '') {
    if ($expected !== $actual) {
        throw new RuntimeException(($msg ? "$msg: " : '') . "Expected " . json_encode($expected) . " but got " . json_encode($actual));
    }
}
function assertTrue($value, $msg = '') {
    if ($value !== true) throw new RuntimeException(($msg ? "$msg: " : '') . "Expected true but got " . json_encode($value));
}
function assertFalse($value, $msg = '') {
    if ($value !== false) throw new RuntimeException(($msg ? "$msg: " : '') . "Expected false but got " . json_encode($value));
}
function assertNull($value, $msg = '') {
    if ($value !== null) throw new RuntimeException(($msg ? "$msg: " : '') . "Expected null but got " . json_encode($value));
}
function assertNotNull($value, $msg = '') {
    if ($value === null) throw new RuntimeException(($msg ? "$msg: " : '') . "Expected non-null value");
}
function assertThrows($exClass, $fn, $msg = '') {
    try {
        $fn();
        throw new RuntimeException(($msg ? "$msg: " : '') . "Expected $exClass to be thrown");
    } catch (Throwable $e) {
        if (!($e instanceof $exClass)) {
            throw new RuntimeException(($msg ? "$msg: " : '') . "Expected $exClass but got " . get_class($e) . ": " . $e->getMessage());
        }
    }
}

// ---------------------------------------------------------------
// Load app code
// ---------------------------------------------------------------

require __DIR__ . '/../api/db/db.php';
require __DIR__ . '/../api/core.php';

// ===============================================================
echo "\n=== Unit Tests ===\n\n";
// ===============================================================

test('ua_array_is_list() identifies sequential arrays', function () {
    assertTrue(ua_array_is_list([]));
    assertTrue(ua_array_is_list([1, 2, 3]));
    assertFalse(ua_array_is_list(['a' => 1]));
    assertFalse(ua_array_is_list([1 => 'a', 0 => 'b']));
});

test('applyFkDisplayValues() swaps display keys into column', function () {
    $row = ['id' => 1, 'outlet_id' => 5, '__display_outlet_id' => 'Downtown'];
    $joins = [['column' => 'outlet_id']];
    $result = applyFkDisplayValues($row, $joins);
    assertEq('Downtown', $result['outlet_id']);
    assertNull(isset($result['__display_outlet_id']) ? $result['__display_outlet_id'] : null);
});

test('applyFkDisplayValues() leaves row unchanged when no display key', function () {
    $row = ['id' => 1, 'name' => 'Alice'];
    $joins = [['column' => 'outlet_id']];
    $result = applyFkDisplayValues($row, $joins);
    assertEq(['id' => 1, 'name' => 'Alice'], $result);
});

test('validateTable() passes for valid table', function () {
    $cfg = ['tables' => ['users' => []]];
    validateTable('users', $cfg);
    assertTrue(true);
});

test('validateTable() throws NotFoundException for unknown table', function () {
    $cfg = ['tables' => ['users' => []]];
    assertThrows('NotFoundException', function () use ($cfg) {
        validateTable('nonexistent', $cfg);
    });
});

test('validatePermission() passes for allowed action', function () {
    $cfg = ['tables' => ['users' => ['permissions' => ['read' => true]]]];
    validatePermission('users', 'list', $cfg);
    assertTrue(true);
});

test('validatePermission() throws PermissionException for denied action', function () {
    $cfg = ['tables' => ['users' => ['permissions' => ['delete' => false]]]];
    assertThrows('PermissionException', function () use ($cfg) {
        validatePermission('users', 'delete', $cfg);
    });
});

test('validatePermission() defaults to allow when permissions key is absent', function () {
    $cfg = ['tables' => ['users' => []]];
    validatePermission('users', 'delete', $cfg);
    assertTrue(true);
});

// ---------------------------------------------------------------
// DB Setup
// ---------------------------------------------------------------

$core = $GLOBALS['db'];

if ($driver === 'sqlite') {
    $core->connect('sqlite', '', '', '', ':memory:');
} else {
    $core->connect($driver, $host, $user, $pass, $dbname, $port);
}

$pdo = $core->getPdo();

switch ($driver) {
    case 'mysql':
        $pdo->exec("SET FOREIGN_KEY_CHECKS=0");
        $pdo->exec("DROP TABLE IF EXISTS users");
        $pdo->exec("DROP TABLE IF EXISTS outlets");
        $pdo->exec("DROP TABLE IF EXISTS memberships");
        $pdo->exec("SET FOREIGN_KEY_CHECKS=1");
        $pdo->exec("CREATE TABLE memberships (
            id INT AUTO_INCREMENT PRIMARY KEY,
            name VARCHAR(255) NOT NULL,
            tier INT
        ) ENGINE=InnoDB");
        $pdo->exec("CREATE TABLE outlets (
            id INT AUTO_INCREMENT PRIMARY KEY,
            name VARCHAR(255) NOT NULL,
            city VARCHAR(255)
        ) ENGINE=InnoDB");
        $pdo->exec("CREATE TABLE users (
            id INT AUTO_INCREMENT PRIMARY KEY,
            name VARCHAR(255) NOT NULL,
            email VARCHAR(255),
            outlet_id INT,
            membership_id INT,
            status ENUM('active','inactive','banned') DEFAULT 'active',
            age INT,
            created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
            is_active TINYINT(1) DEFAULT 1,
            notes TEXT,
            internal_flag VARCHAR(255),
            FOREIGN KEY (outlet_id) REFERENCES outlets(id),
            FOREIGN KEY (membership_id) REFERENCES memberships(id)
        ) ENGINE=InnoDB");
        break;

    case 'pgsql':
        $pdo->exec("DROP TABLE IF EXISTS users CASCADE");
        $pdo->exec("DROP TABLE IF EXISTS outlets CASCADE");
        $pdo->exec("DROP TABLE IF EXISTS memberships CASCADE");
        $pdo->exec("CREATE TABLE memberships (
            id SERIAL PRIMARY KEY,
            name TEXT NOT NULL,
            tier INTEGER
        )");
        $pdo->exec("CREATE TABLE outlets (
            id SERIAL PRIMARY KEY,
            name TEXT NOT NULL,
            city TEXT
        )");
        $pdo->exec("CREATE TABLE users (
            id SERIAL PRIMARY KEY,
            name TEXT NOT NULL,
            email TEXT,
            outlet_id INTEGER REFERENCES outlets(id),
            membership_id INTEGER REFERENCES memberships(id),
            status TEXT DEFAULT 'active',
            age INTEGER,
            created_at TIMESTAMP DEFAULT NOW(),
            is_active SMALLINT DEFAULT 1,
            notes TEXT,
            internal_flag TEXT
        )");
        break;

    case 'sqlite':
    default:
        $pdo->exec("CREATE TABLE memberships (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, tier INTEGER)");
        $pdo->exec("CREATE TABLE outlets (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, city TEXT)");
        $pdo->exec("
            CREATE TABLE users (
                id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, email TEXT,
                outlet_id INTEGER, membership_id INTEGER, status TEXT DEFAULT 'active',
                age INTEGER, created_at TEXT DEFAULT (datetime('now')), is_active INTEGER DEFAULT 1,
                notes TEXT, internal_flag TEXT,
                FOREIGN KEY (outlet_id) REFERENCES outlets(id),
                FOREIGN KEY (membership_id) REFERENCES memberships(id)
            )
        ");
        break;
}

// Seed data — identical across all drivers
$pdo->exec("INSERT INTO memberships (name, tier) VALUES ('Bronze', 1), ('Silver', 2), ('Gold', 3)");
$pdo->exec("INSERT INTO outlets (name, city) VALUES ('Downtown Branch', 'NYC'), ('Uptown Branch', 'NYC'), ('West Side', 'LA')");
$pdo->exec("
    INSERT INTO users (name, email, outlet_id, membership_id, status, age, is_active, notes, internal_flag) VALUES
    ('Alice', 'alice@example.com', 1, 3, 'active', 30, 1, 'VIP', 'internal1'),
    ('Bob', 'bob@example.com', 2, 1, 'inactive', 25, 0, NULL, 'internal2'),
    ('Charlie', 'charlie@example.com', 1, 2, 'active', 40, 1, 'Regular', NULL),
    ('Diana', 'diana@example.com', 3, 3, 'banned', 22, 0, NULL, NULL),
    ('Eve', 'eve@example.com', 2, 1, 'active', 35, 1, 'New customer', NULL)
");

$config = [
    'database' => ['type' => $driver, 'host' => $host, 'name' => $dbname, 'user' => $user, 'pass' => $pass],
    'tables' => [
        'users' => [
            'label' => 'Users',
            'columns' => [
                'id' => ['readonly' => true],
                'name' => ['type' => 'string', 'required' => true],
                'email' => true,
                'outlet_id' => ['type' => 'large_fk', 'reference' => 'outlets.id', 'display' => 'outlets.name', 'label' => 'Outlet Name'],
                'membership_id' => ['type' => 'small_fk', 'reference' => 'memberships.id', 'display' => 'memberships.name'],
                'status' => ['type' => 'enum', 'options' => ['active', 'inactive', 'banned']],
                'age' => ['type' => 'int'],
                'created_at' => ['type' => 'date', 'readonly' => true],
                'is_active' => ['type' => 'bool'],
                'notes' => ['type' => 'text'],
                'internal_flag' => false,
            ],
            'permissions' => ['create' => true, 'read' => true, 'update' => true, 'delete' => false],
            'bulk_updates' => ['status' => ['active', 'inactive', 'banned'], 'membership_id' => 'small_fk'],
        ],
        'outlets' => [
            'label' => 'Outlets',
            'columns' => ['id' => ['readonly' => true], 'name' => ['type' => 'string', 'required' => true], 'city' => ['type' => 'string']],
            'permissions' => ['create' => true, 'read' => true, 'update' => true, 'delete' => true],
        ],
        'memberships' => [
            'label' => 'Memberships',
            'columns' => ['id' => ['readonly' => true], 'name' => ['type' => 'string', 'required' => true], 'tier' => ['type' => 'int']],
        ],
    ],
];

// ===============================================================
echo "\n=== Db: Schema Introspection ===\n\n";
// ===============================================================

test('fields() returns column info', function () use ($core) {
    $fields = $core->fields('users');
    assertNotNull(isset($fields['id']) ? $fields['id'] : null);
    assertNotNull(isset($fields['name']) ? $fields['name'] : null);
    assertTrue($fields['id']['primary']);
});

test('foreignKeys() detects FK relationships', function () use ($core) {
    $fks = $core->foreignKeys('users');
    assertEq('outlets', isset($fks['outlet_id']['table']) ? $fks['outlet_id']['table'] : null);
    assertEq('memberships', isset($fks['membership_id']['table']) ? $fks['membership_id']['table'] : null);
});

test('insert() returns a positive integer ID', function () use ($core) {
    $id = $core->insert('outlets', ['name' => 'Test Branch', 'city' => 'Boston']);
    assertTrue((int) $id > 0, 'lastInsertId should be positive');
    assertEq('4', (string)(int)$id, 'Should be the 4th outlet');
});

test('detail() fetches single record', function () use ($core) {
    $row = $core->detail('users', ['id', 'name', 'email'], 'id', 1);
    assertEq('Alice', $row['name']);
});

test('detail() returns null for missing record', function () use ($core) {
    assertNull($core->detail('users', ['id', 'name'], 'id', 999));
});

test('listRecords() with pagination', function () use ($core) {
    $result = $core->listRecords('users', ['id', 'name'], [], [], null, 2, 0);
    assertEq(2, count($result['rows']));
    assertEq(5, $result['total']);
});

test('listRecords() with WHERE clause', function () use ($core) {
    $result = $core->listRecords('users', ['id', 'name'], [
        ['sql' => $core->escapeIdentifier('users') . '.' . $core->escapeIdentifier('status') . ' = ?', 'params' => ['active']],
    ]);
    assertEq(3, $result['total']);
});

test('update() modifies a record', function () use ($core) {
    $core->update('users', ['name' => 'Alice Updated'], 'id', 1);
    $row = $core->detail('users', ['name'], 'id', 1);
    assertEq('Alice Updated', $row['name']);
    $core->update('users', ['name' => 'Alice'], 'id', 1);
});

test('delete() removes a record', function () use ($core, $pdo) {
    $pdo->exec("INSERT INTO outlets (name, city) VALUES ('Temp Branch', 'Temp')");
    $id = $pdo->lastInsertId();
    assertEq(1, $core->delete('outlets', 'id', $id));
    assertNull($core->detail('outlets', ['id'], 'id', $id));
});

test('bulkUpdate() updates multiple records', function () use ($core) {
    $affected = $core->bulkUpdate('users', 'status', 'inactive', 'id', [1, 2]);
    try {
        assertEq(2, $affected);
    } finally {
        $core->update('users', ['status' => 'active'], 'id', 1);
        $core->update('users', ['status' => 'inactive'], 'id', 2);
    }
});

test('foreignKeyExists() checks correctly', function () use ($core) {
    assertTrue($core->foreignKeyExists('outlets', 'id', 1));
    assertFalse($core->foreignKeyExists('outlets', 'id', 999));
});

test('allRows() loads reference table', function () use ($core) {
    $rows = $core->allRows('memberships', 'id', 'name');
    assertEq(3, count($rows));
    assertEq('Bronze', $rows[0]['label']);
});

test('escapeIdentifier() sanitizes identifiers', function () use ($core, $driver) {
    $q = $driver === 'pgsql' ? '"' : '`';
    assertEq("{$q}users{$q}", $core->escapeIdentifier('users'));
    assertEq("{$q}usersDROPTABLEusers{$q}", $core->escapeIdentifier('users; DROP TABLE users; --'));
    assertEq("{$q}nameOR11{$q}", $core->escapeIdentifier("name' OR '1'='1"));
});

test('mapType() maps correctly', function () use ($core) {
    assertEq('int',    $core->mapType('INTEGER'));
    assertEq('string', $core->mapType('VARCHAR(255)'));
    assertEq('text',   $core->mapType('TEXT'));
    assertEq('date',   $core->mapType('DATETIME'));
    assertEq('bool',   $core->mapType('tinyint(1)'));
    assertEq('bool',   $core->mapType('boolean'));
    assertEq('int',    $core->mapType('serial'));
});

// ===============================================================
echo "\n=== Schema Handler ===\n\n";
// ===============================================================

test('handleSchema() returns all configured tables', function () use ($config) {
    $result = handleSchema($config);
    assertTrue($result['success']);
    assertNotNull(isset($result['data']['users']) ? $result['data']['users'] : null);
    assertNotNull(isset($result['data']['outlets']) ? $result['data']['outlets'] : null);
    assertNotNull(isset($result['data']['memberships']) ? $result['data']['memberships'] : null);
});

test('handleSchema() excludes hidden columns', function () use ($config) {
    $result = handleSchema($config);
    $userCols = $result['data']['users']['columns'];
    assertNull(isset($userCols['internal_flag']) ? $userCols['internal_flag'] : null);
    assertNotNull(isset($userCols['name']) ? $userCols['name'] : null);
});

test('handleSchema() includes permissions', function () use ($config) {
    $result = handleSchema($config);
    $perms = $result['data']['users']['permissions'];
    assertTrue($perms['create']);
    assertTrue($perms['read']);
    assertTrue($perms['update']);
    assertFalse($perms['delete']);
});

test('handleSchema() includes enum options', function () use ($config) {
    $result = handleSchema($config);
    $opts = $result['data']['users']['columns']['status']['options'];
    assertEq(3, count($opts));
    assertEq('active', $opts[0]['value']);
});

test('handleSchema() loads small_fk options', function () use ($config) {
    $result = handleSchema($config);
    assertEq(3, count($result['data']['users']['columns']['membership_id']['options']));
});

test('handleSchema() includes bulk_updates', function () use ($config) {
    $result = handleSchema($config);
    $bu = $result['data']['users']['bulk_updates'];
    assertEq(['active', 'inactive', 'banned'], $bu['status']);
    assertEq(3, count($bu['membership_id']));
});

test('handleSchema() includes FK reference and display', function () use ($config) {
    $result = handleSchema($config);
    $col = $result['data']['users']['columns']['outlet_id'];
    assertEq('outlets.id', $col['reference']);
    assertEq('outlets.name', $col['display']);
    assertEq('Outlet Name', $col['label']);
});

// ===============================================================
echo "\n=== Validation ===\n\n";
// ===============================================================

test('validateTable() passes for valid table', function () use ($config) {
    validateTable('users', $config);
    assertTrue(true);
});

test('validateTable() throws for invalid table', function () use ($config) {
    assertThrows('NotFoundException', function () use ($config) { validateTable('nonexistent', $config); });
});

test('validatePermission() passes for allowed action', function () use ($config) {
    validatePermission('users', 'list', $config);
    assertTrue(true);
});

test('validatePermission() throws for denied action', function () use ($config) {
    assertThrows('PermissionException', function () use ($config) { validatePermission('users', 'delete', $config); });
});

test('validateColumns() passes for valid columns', function () use ($config) {
    validateColumns(['name' => 'test', 'email' => 'test@test.com'], 'users', $config);
    assertTrue(true);
});

test('validateColumns() throws for invalid column', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) { validateColumns(['hacker_field' => 'value'], 'users', $config); });
});

test('validateColumns() throws for hidden column', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) { validateColumns(['internal_flag' => 'value'], 'users', $config); });
});

test('stripReadonlyFields() removes readonly fields', function () use ($config) {
    $data = stripReadonlyFields(['id' => 999, 'name' => 'test', 'created_at' => '2024-01-01'], 'users', $config);
    assertNull(isset($data['id']) ? $data['id'] : null);
    assertNull(isset($data['created_at']) ? $data['created_at'] : null);
    assertEq('test', $data['name']);
});

test('validateData() throws for missing required field on create', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) { validateData([], 'users', $config, true); });
});

test('validateData() allows missing required field on update', function () use ($config) {
    validateData(['email' => 'new@test.com'], 'users', $config, false);
    assertTrue(true);
});

test('validateData() throws for invalid int', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) { validateData(['age' => 'not-a-number'], 'users', $config); });
});

test('validateData() throws for invalid enum', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) { validateData(['status' => 'invalid_status'], 'users', $config); });
});

test('validateData() passes for valid enum', function () use ($config) {
    validateData(['status' => 'active'], 'users', $config);
    assertTrue(true);
});

test('validateData() throws for invalid FK reference', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) { validateData(['outlet_id' => 999], 'users', $config); });
});

test('validateData() passes for valid FK reference', function () use ($config) {
    validateData(['outlet_id' => 1], 'users', $config);
    assertTrue(true);
});

// ===============================================================
echo "\n=== List Handler ===\n\n";
// ===============================================================

test('handleList() returns paginated results', function () use ($config) {
    $result = handleList(['table' => 'users', 'page' => 1, 'per_page' => 2], $config);
    assertTrue($result['success']);
    assertEq(2, count($result['data']));
    assertEq(5, $result['meta']['total']);
    assertEq(3, $result['meta']['total_pages']);
});

test('handleList() page 2', function () use ($config) {
    $result = handleList(['table' => 'users', 'page' => 2, 'per_page' => 2], $config);
    assertEq(2, count($result['data']));
    assertEq(2, $result['meta']['page']);
});

test('handleList() with string filter (LIKE)', function () use ($config) {
    $result = handleList(['table' => 'users', 'filters' => ['name' => 'ali']], $config);
    assertEq(1, $result['meta']['total']);
    assertEq('Alice', $result['data'][0]['name']);
});

test('handleList() with enum filter (IN)', function () use ($config) {
    $result = handleList(['table' => 'users', 'filters' => ['status' => ['active', 'banned']]], $config);
    assertEq(4, $result['meta']['total']);
});

test('handleList() with int range filter', function () use ($config) {
    $result = handleList(['table' => 'users', 'filters' => ['age' => ['min' => 30, 'max' => 40]]], $config);
    assertEq(3, $result['meta']['total']);
});

test('handleList() with bool filter', function () use ($config) {
    $result = handleList(['table' => 'users', 'filters' => ['is_active' => true]], $config);
    assertEq(3, $result['meta']['total']);
});

test('handleList() with FK filter (IN)', function () use ($config) {
    $result = handleList(['table' => 'users', 'filters' => ['outlet_id' => [1]]], $config);
    assertEq(2, $result['meta']['total']);
});

test('handleList() with sorting', function () use ($config) {
    $result = handleList(['table' => 'users', 'sort' => ['column' => 'name', 'direction' => 'desc']], $config);
    assertEq('Eve', $result['data'][0]['name']);
});

test('handleList() joins FK display values', function () use ($config) {
    $result = handleList(['table' => 'users', 'per_page' => 1, 'sort' => ['column' => 'id', 'direction' => 'asc']], $config);
    $row = $result['data'][0];
    assertEq('Downtown Branch', $row['outlet_id']);
    assertEq('Gold', $row['membership_id']);
});

test('handleList() excludes hidden columns', function () use ($config) {
    $result = handleList(['table' => 'users', 'per_page' => 1], $config);
    assertNull(isset($result['data'][0]['internal_flag']) ? $result['data'][0]['internal_flag'] : null);
});

test('handleList() rejects per_page > 1000', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) { handleList(['table' => 'users', 'per_page' => 1001], $config); });
});

test('handleList() throws for non-existent table', function () use ($config) {
    assertThrows('NotFoundException', function () use ($config) { handleList(['table' => 'admin_secrets'], $config); });
});

// ===============================================================
echo "\n=== Detail Handler ===\n\n";
// ===============================================================

test('handleDetail() returns a record', function () use ($config) {
    $result = handleDetail(['table' => 'users', 'id' => 1], $config);
    assertTrue($result['success']);
    assertEq('Alice', $result['data']['name']);
});

test('handleDetail() joins FK display values', function () use ($config) {
    $result = handleDetail(['table' => 'users', 'id' => 1], $config);
    assertEq('Downtown Branch', $result['data']['outlet_id']);
    assertEq('Gold', $result['data']['membership_id']);
});

test('handleDetail() throws for non-existent record', function () use ($config) {
    assertThrows('NotFoundException', function () use ($config) { handleDetail(['table' => 'users', 'id' => 999], $config); });
});

test('handleDetail() throws for non-existent table', function () use ($config) {
    assertThrows('NotFoundException', function () use ($config) { handleDetail(['table' => 'secrets', 'id' => 1], $config); });
});

// ===============================================================
echo "\n=== Create Handler ===\n\n";
// ===============================================================

test('handleCreate() inserts and returns record', function () use ($config) {
    $result = handleCreate([
        'table' => 'users',
        'data' => ['name' => 'Frank', 'email' => 'frank@example.com', 'outlet_id' => 1, 'membership_id' => 2, 'status' => 'active', 'age' => 28, 'is_active' => 1, 'notes' => 'Test user'],
    ], $config);
    assertTrue($result['success']);
    assertEq('Frank', $result['data']['name']);
});

test('handleCreate() strips readonly fields', function () use ($config) {
    $result = handleCreate([
        'table' => 'users',
        'data' => ['id' => 999, 'name' => 'Grace', 'email' => 'grace@example.com', 'status' => 'active'],
    ], $config);
    assertTrue($result['success']);
    assertTrue($result['data']['id'] != 999, 'id should be auto-generated');
});

test('handleCreate() throws for missing required field', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) {
        handleCreate(['table' => 'users', 'data' => ['email' => 'test@test.com']], $config);
    });
});

test('handleCreate() throws for invalid column', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) {
        handleCreate(['table' => 'users', 'data' => ['name' => 'Test', 'hacker_field' => 'hacked']], $config);
    });
});

test('handleCreate() throws for hidden column', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) {
        handleCreate(['table' => 'users', 'data' => ['name' => 'Test', 'internal_flag' => 'hacked']], $config);
    });
});

// ===============================================================
echo "\n=== Update Handler ===\n\n";
// ===============================================================

test('handleUpdate() updates and returns record', function () use ($config) {
    $result = handleUpdate(['table' => 'users', 'id' => 2, 'data' => ['name' => 'Bob Updated']], $config);
    try {
        assertTrue($result['success']);
        assertEq('Bob Updated', $result['data']['name']);
    } finally {
        handleUpdate(['table' => 'users', 'id' => 2, 'data' => ['name' => 'Bob']], $config);
    }
});

test('handleUpdate() strips readonly fields silently', function () use ($config) {
    $result = handleUpdate(['table' => 'users', 'id' => 2, 'data' => ['id' => 999, 'name' => 'Bob Test']], $config);
    try {
        assertTrue($result['success']);
        assertEq(2, (int) $result['data']['id']);
    } finally {
        handleUpdate(['table' => 'users', 'id' => 2, 'data' => ['name' => 'Bob']], $config);
    }
});

test('handleUpdate() throws for non-existent record', function () use ($config) {
    assertThrows('NotFoundException', function () use ($config) {
        handleUpdate(['table' => 'users', 'id' => 999, 'data' => ['name' => 'Nobody']], $config);
    });
});

test('handleUpdate() throws for invalid column', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) {
        handleUpdate(['table' => 'users', 'id' => 1, 'data' => ['secret_col' => 'value']], $config);
    });
});

// ===============================================================
echo "\n=== Delete Handler ===\n\n";
// ===============================================================

test('handleDelete() throws PermissionException when denied', function () use ($config) {
    assertThrows('PermissionException', function () use ($config) {
        handleDelete(['table' => 'users', 'id' => 1], $config);
    });
});

test('handleDelete() works on table with delete permission', function () use ($config, $pdo) {
    $pdo->exec("INSERT INTO outlets (name, city) VALUES ('Delete Me', 'Nowhere')");
    $id = $pdo->lastInsertId();
    $result = handleDelete(['table' => 'outlets', 'id' => $id], $config);
    assertTrue($result['success']);
});

test('handleDelete() throws for non-existent record', function () use ($config) {
    assertThrows('NotFoundException', function () use ($config) {
        handleDelete(['table' => 'outlets', 'id' => 999], $config);
    });
});

// ===============================================================
echo "\n=== Bulk Update Handler ===\n\n";
// ===============================================================

test('handleBulkUpdate() updates multiple records', function () use ($config, $core) {
    $result = handleBulkUpdate(['table' => 'users', 'ids' => [1, 2, 3], 'field' => 'status', 'value' => 'inactive'], $config);
    try {
        assertTrue($result['success']);
        assertEq(3, $result['affected']);
    } finally {
        $core->update('users', ['status' => 'active'], 'id', 1);
        $core->update('users', ['status' => 'inactive'], 'id', 2);
        $core->update('users', ['status' => 'active'], 'id', 3);
    }
});

test('handleBulkUpdate() throws for disallowed field', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) {
        handleBulkUpdate(['table' => 'users', 'ids' => [1, 2], 'field' => 'name', 'value' => 'Hacked'], $config);
    });
});

test('handleBulkUpdate() throws for invalid value', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) {
        handleBulkUpdate(['table' => 'users', 'ids' => [1, 2], 'field' => 'status', 'value' => 'invalid_status'], $config);
    });
});

test('handleBulkUpdate() throws for empty ids', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) {
        handleBulkUpdate(['table' => 'users', 'ids' => [], 'field' => 'status', 'value' => 'active'], $config);
    });
});

// ===============================================================
echo "\n=== Security Tests ===\n\n";
// ===============================================================

test('escapeIdentifier() strips SQL injection from identifiers', function () use ($core, $driver) {
    $q = $driver === 'pgsql' ? '"' : '`';
    assertEq("{$q}usersDROPTABLEusers{$q}", $core->escapeIdentifier("users; DROP TABLE users; --"));
    assertEq("{$q}nameOR11{$q}", $core->escapeIdentifier("name' OR '1'='1"));
});

test('Cannot access table not in config', function () use ($config) {
    $systemTable = $config['database']['type'] === 'sqlite' ? 'sqlite_master' : 'information_schema';
    assertThrows('NotFoundException', function () use ($config, $systemTable) {
        handleList(['table' => $systemTable], $config);
    });
});

test('Cannot write hidden columns', function () use ($config) {
    assertThrows('ValidationException', function () use ($config) {
        handleCreate(['table' => 'users', 'data' => ['name' => 'Hacker', 'internal_flag' => 'pwned']], $config);
    });
});

test('Cannot bypass readonly on update', function () use ($config) {
    $result = handleUpdate(['table' => 'users', 'id' => 1, 'data' => ['id' => 9999, 'name' => 'Alice']], $config);
    assertEq(1, (int) $result['data']['id']);
});

// ---------------------------------------------------------------
// Summary
// ---------------------------------------------------------------

echo "\n" . str_repeat('=', 50) . "\n";
echo "Results: {$testResults['pass']} passed, {$testResults['fail']} failed\n";

if ($testResults['fail'] > 0) {
    echo "\nFailed tests:\n";
    foreach ($testResults['errors'] as $err) {
        echo "  - $err\n";
    }
    exit(1);
}

echo "\nAll tests passed!\n";
exit(0);
