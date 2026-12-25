/** Inside the views over all projects: components that show a task then say which project it is from. */
import { getContext, setContext } from 'svelte';

const KEY = Symbol('all projects');
export const provideAllProjects = () => setContext(KEY, true);
export const inAllProjects = (): boolean => getContext(KEY) === true;
