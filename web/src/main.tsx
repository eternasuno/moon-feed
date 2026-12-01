import { render } from '@solidjs/web';
import { App } from './app';
import './index.css';

const root = document.getElementById('root');
if (!root) {
  throw new Error('Missing application root');
}

const dispose = render(() => <App />, root);
import.meta.hot?.dispose(dispose);
