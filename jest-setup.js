// Jest setup provided by Grafana scaffolding
import './.config/jest-setup';

// React's scheduler keeps a MessageChannel port open, which stops Jest from exiting when the
// tests run in one process. Without MessageChannel it falls back to setTimeout.
delete global.MessageChannel;
