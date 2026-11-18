<?php
/**
 * Universal Admin - API Entry Point
 *
 * Single endpoint: POST /api.php
 * All requests/responses are JSON.
 * Compatible with PHP 7.4+.
 */

define('UNIVERSAL_ADMIN_API', true);

require __DIR__ . '/db/db.php';
require __DIR__ . '/core.php';

$config = require __DIR__ . '/config.php';

header('Content-Type: application/json; charset=utf-8');

if ($_SERVER['REQUEST_METHOD'] !== 'POST') {
    jsonError('Method not allowed', 405);
}

$request = json_decode(file_get_contents('php://input'), true);
if (!is_array($request)) {
    jsonError('Invalid JSON body', 400);
}

$action = isset($request['action']) ? $request['action'] : '';

try {
    db_connect(
        $config['database']['type'],
        $config['database']['host'],
        $config['database']['user'],
        $config['database']['pass'],
        $config['database']['name'],
        isset($config['database']['port']) ? $config['database']['port'] : null
    );
} catch (Throwable $e) {
    jsonError('Database connection failed: ' . $e->getMessage(), 500);
}

try {
    switch ($action) {
        case 'schema':      $result = handleSchema($config); break;
        case 'list':        $result = handleList($request, $config); break;
        case 'detail':      $result = handleDetail($request, $config); break;
        case 'create':      $result = handleCreate($request, $config); break;
        case 'update':      $result = handleUpdate($request, $config); break;
        case 'delete':      $result = handleDelete($request, $config); break;
        case 'bulk_update': $result = handleBulkUpdate($request, $config); break;
        default:            jsonError('Invalid action'); break;
    }

    echo json_encode($result);
} catch (ValidationException $e) {
    jsonError($e->getMessage(), 400);
} catch (PermissionException $e) {
    jsonError($e->getMessage(), 403);
} catch (NotFoundException $e) {
    jsonError($e->getMessage(), 404);
} catch (Throwable $e) {
    jsonError('Internal error: ' . $e->getMessage(), 500);
}

exit;

function jsonError($message, $httpCode = 400) {
    http_response_code($httpCode);
    echo json_encode(['success' => false, 'error' => $message]);
    exit;
}
