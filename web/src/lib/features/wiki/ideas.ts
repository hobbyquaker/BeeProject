/** What a household can start its wiki with. Titles and first texts are in the messages. */
import { ChefHat, FileSignature, House, WashingMachine } from '@lucide/svelte';
import type { IconComponent } from '$lib/components/ui';

export type IdeaId = 'house' | 'devices' | 'contracts' | 'recipes';
export const ideas: { id: IdeaId; icon: IconComponent }[] = [
	{ id: 'house', icon: House },
	{ id: 'devices', icon: WashingMachine },
	{ id: 'contracts', icon: FileSignature },
	{ id: 'recipes', icon: ChefHat }
];
export const ideaById = (id: string | null) => ideas.find((i) => i.id === id);
export const ideaHref = (id: IdeaId) => `/wiki?new&idea=${id}`;
