// PM2 process file for tdmgo.
//
//   npm run build && go build -o tdmgo .
//   pm2 start ecosystem.config.cjs
//   pm2 save
//
// The application reads .env from its own directory; the values below only
// pin what a server deployment should not take from a developer's .env.
module.exports = {
    apps: [
        {
            name: 'tdmgo',
            script: './tdmgo',
            args: 'serve',
            cwd: __dirname,
            interpreter: 'none',
            exec_mode: 'fork',
            autorestart: true,
            max_restarts: 10,
            // The server gives in-flight requests 20 seconds after SIGINT to
            // finish (SERVER_SHUTDOWN_TIMEOUT). PM2's default of 1.6 seconds
            // would SIGKILL a log stream or a claim write mid-flight.
            kill_timeout: 25000,
            restart_delay: 2000,
            max_memory_restart: '600M',
            time: true,
            env: {
                APP_ENV: 'production',
                APP_DEBUG: 'false',
                SERVER_PORT: '8000',
            },
        },
    ],
};
