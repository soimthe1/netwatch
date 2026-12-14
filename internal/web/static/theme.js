// Runs before first paint so the saved theme never flashes.
document.documentElement.dataset.theme = localStorage.getItem('nw-theme') === 'dark' ? 'dark' : 'light';
