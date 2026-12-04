import clsx from 'clsx';
import { ref } from 'tsx-vanilla';

import { IndividualSimUI } from '../../../individual_sim_ui';
import { BulkComboResult, BulkRankingMetric, ItemSpecWithSlot, UnitMetrics } from '../../../proto/api';
import { TypedEvent } from '../../../typed_event';
import { Component } from '../../component';
import { ItemRenderer } from '../../gear_picker/gear_picker';

export default class BulkSimResultRenderer extends Component {
	constructor(parent: HTMLElement, simUI: IndividualSimUI<any>, result: BulkComboResult, metric = BulkRankingMetric.BulkRankDps) {
		super(parent, '.bulk-sim-results');
		// For metrics other than DPS this is the gain in that metric.
		const dpsDelta = result.dpsDelta;
		const [metricValue, metricLabel] = BulkSimResultRenderer.metric(result.unitMetrics!, metric);
		// About 95% of the time the true gain is within 2 standard errors of the measured one.
		const margin = 2 * result.dpsDeltaStderr;
		const withinNoise = !!result.itemsAdded?.length && Math.abs(dpsDelta) <= margin;

		const equipButtonRef = ref<HTMLButtonElement>();
		const dpsDeltaRef = ref<HTMLDivElement>();
		const itemsContainerRef = ref<HTMLDivElement>();
		parent.appendChild(
			<>
				<div className="results-sim">
					<div className={clsx('bulk-result-body-dps bulk-items-text-line results-sim-dps', BulkSimResultRenderer.visibilityClass(metric))}>
						<span className="topline-result-avg">{this.formatDps(metricValue)}</span>
						{metricLabel && <span className="bulk-result-metric-label"> {metricLabel}</span>}

						<span ref={dpsDeltaRef} className={clsx(dpsDelta >= 0 ? 'bulk-result-header-positive' : 'bulk-result-header-negative')}>
							{/* TMI: lower is better, and the engine reports the reduction. Show the change in TMI itself. */}
							{this.formatDpsDelta(metric === BulkRankingMetric.BulkRankTmi ? -dpsDelta : dpsDelta)}
							{margin > 0 && <span className="bulk-result-margin"> ± {this.formatDps(margin)}</span>}
						</span>
						{withinNoise && (
							<span
								className="bulk-result-noise badge bg-secondary"
								title={`The gain is smaller than its margin of error after ${result.iterations} runs, so this could be no better than your current gear. Run more iterations to tell them apart.`}>
								Too close to call
							</span>
						)}

						<p className="talent-loadout-text">
							{result.talentLoadout && typeof result.talentLoadout === 'object' ? (
								typeof result.talentLoadout.name === 'string' && <>Talent loadout used: {result.talentLoadout.name}</>
							) : (
								<>Current talents</>
							)}
						</p>
					</div>
				</div>
				<div ref={itemsContainerRef} className="bulk-gear-combo"></div>
				{!!result.itemsAdded?.length && (
					<button ref={equipButtonRef} className="btn btn-primary bulk-equipit">
						Equip
					</button>
				)}
			</>,
		);

		if (!!result.itemsAdded?.length) {
			equipButtonRef.value?.addEventListener('click', () => {
				result.itemsAdded.forEach(itemAdded => {
					const item = simUI.sim.db.lookupItemSpec(itemAdded.item!);
					simUI.player.equipItem(TypedEvent.nextEventID(), itemAdded.slot, item);
					simUI.simHeader.activateTab('gear-tab');
				});
			});

			const items = (<></>) as HTMLElement;
			for (const is of result.itemsAdded) {
				const itemContainer = (<div className="bulk-result-item" />) as HTMLElement;
				const item = simUI.sim.db.lookupItemSpec(is.item!);
				const renderer = new ItemRenderer(items, itemContainer, simUI.player);
				renderer.update(item!);
				renderer.nameElem.appendChild(<a className="bulk-result-item-slot">{this.itemSlotName(is)}</a>);
				items.appendChild(itemContainer);
			}
			itemsContainerRef.value?.appendChild(items);
		} else if (!result.talentLoadout || typeof result.talentLoadout !== 'object') {
			dpsDeltaRef.value?.classList.add('hide');
			parent.appendChild(<p>No changes - this is your currently equipped gear!</p>);
		}
	}

	// The page hides metrics that don't apply to the spec (healer pages hide damage numbers), so tag
	// the score line with the kind of number it shows. TMI is always shown.
	static visibilityClass(metric: BulkRankingMetric): string {
		switch (metric) {
			case BulkRankingMetric.BulkRankHps:
				return 'healing-metrics';
			case BulkRankingMetric.BulkRankTps:
				return 'threat-metrics';
			case BulkRankingMetric.BulkRankTmi:
				return '';
			default:
				return 'damage-metrics';
		}
	}

	// The ranked metric's value and, when it isn't DPS, its label.
	static metric(um: UnitMetrics, metric: BulkRankingMetric): [number, string] {
		switch (metric) {
			case BulkRankingMetric.BulkRankHps:
				return [um.hps?.avg ?? 0, 'HPS'];
			case BulkRankingMetric.BulkRankTps:
				return [um.threat?.avg ?? 0, 'TPS'];
			case BulkRankingMetric.BulkRankTmi:
				return [um.tmi?.avg ?? 0, 'TMI'];
			default:
				return [um.dps?.avg ?? 0, ''];
		}
	}

	private formatDps(dps: number): string {
		return (Math.round(dps * 100) / 100).toFixed(2);
	}

	private formatDpsDelta(delta: number): string {
		return (delta >= 0 ? '+' : '') + this.formatDps(delta);
	}

	private itemSlotName(is: ItemSpecWithSlot): string {
		return JSON.parse(ItemSpecWithSlot.toJsonString(is, { emitDefaultValues: true }))['slot'].replace('ItemSlot', '');
	}
}
