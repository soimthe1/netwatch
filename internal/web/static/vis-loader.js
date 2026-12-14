// vis-network ships as an ES module; expose it to app.js as window.vis.
import { Network, DataSet } from './vis-network.js';
window.vis = { Network, DataSet };
window.dispatchEvent(new Event('vis-ready'));
