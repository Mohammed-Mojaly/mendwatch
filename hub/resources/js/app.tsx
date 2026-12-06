import '../css/app.css';
import { createInertiaApp } from '@inertiajs/react';
import AppLayout from './layouts/AppLayout';
import GuestLayout from './layouts/GuestLayout';
import type { SharedProps } from './types';

void createInertiaApp({
    serverHead: true,
    title: (title, page) => {
        const app = typeof page.props.name === 'string' ? page.props.name : 'Mendwatch';
        return title ? `${title} · ${app}` : app;
    },
    layout: (name, page) => {
        if (name === 'Error') {
            return (page.props as Partial<SharedProps>).auth?.user ? AppLayout : GuestLayout;
        }
        return name === 'Setup' || name.startsWith('Auth/') ? GuestLayout : AppLayout;
    },
    progress: {
        color: '#14907e',
        showSpinner: false,
    },
});
