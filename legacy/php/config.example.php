<?php
if (!defined('UNIVERSAL_ADMIN_API')) die('Access denied');

return [
    'app_name' => 'My App',  // optional, defaults to "Universal Admin"

    'database' => [
        'type' => 'mysql',       // mysql, pgsql, sqlite
        'host' => 'localhost',
        'name' => 'myapp',
        'user' => 'admin',
        'pass' => 'secret',
        'port' => 3306,
    ],

    'tables' => [
        'users' => [
            'label' => 'Users',
            'columns' => [
                'id' => [
                    'readonly' => true,
                ],
                'name' => [
                    'type' => 'string',
                    'required' => true,
                ],
                'email' => true,
                'organization_id' => [
                    'type' => 'large_fk',
                ],
                'outlet_id' => [
                    'type' => 'large_fk',
                    'reference' => 'outlets.id',
                    'display' => 'outlets.name',
                    'label' => 'Outlet Name',
                ],
                'membership_id' => [
                    'type' => 'small_fk',
                    'reference' => 'memberships.id',
                    'display' => 'memberships.name',
                ],
                'status' => [
                    'type' => 'enum',
                    'options' => ['active', 'inactive', 'banned'],
                ],
                'age' => [
                    'type' => 'int',
                ],
                'created_at' => [
                    'type' => 'date',
                    'readonly' => true,
                ],
                'is_active' => [
                    'type' => 'bool',
                ],
                'notes' => [
                    'type' => 'text',
                ],
                'internal_flag' => false,
            ],
            'permissions' => [
                'create' => true,
                'read' => true,
                'update' => true,
                'delete' => false,
            ],
            'bulk_updates' => [
                'status' => ['active', 'inactive', 'banned'],
                'membership_id' => 'small_fk',
            ],
        ],

        'outlets' => [
            'label' => 'Outlets',
            'columns' => [
                'id' => ['readonly' => true],
                'name' => ['type' => 'string', 'required' => true],
                'city' => ['type' => 'string'],
            ],
        ],

        'memberships' => [
            'label' => 'Memberships',
            'columns' => [
                'id' => ['readonly' => true],
                'name' => ['type' => 'string', 'required' => true],
                'tier' => ['type' => 'int'],
            ],
        ],
    ],
];
