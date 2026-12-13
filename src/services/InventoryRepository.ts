import type { InventoryItem } from '../models/InventoryItem';
import type { InventoryRepository as InventoryPort, StoredInventoryItem, Schema, OperationResult } from '../api/contracts';
import { ApiInventoryRepository } from '../api/Repositories';

const fromStored = (item: StoredInventoryItem): InventoryItem => ({ id: item.id, name: item.name, stock: item.stock, category: item.category ?? '' });
const toEditItem = (item: InventoryItem): Schema['InventoryEditItem'] => ({ id: item.id, name: item.name, stock: item.stock, category: item.category || null });

export class InventoryRepository {
  constructor(private readonly repository: InventoryPort = new ApiInventoryRepository()) {}
  /** Returns names skipped because an item with the same name already exists. */
  appendMany(channelId: string, items: Omit<InventoryItem, 'id'>[]): Promise<string[]> {
    return this.repository.appendMany(channelId, items.map(item => ({ name: item.name, stock: item.stock, category: item.category || null })));
  }
  async resolveByName(channelId: string, name: string): Promise<InventoryItem> { return fromStored(await this.repository.resolveByName(channelId, name)); }
  async apply(channelId: string, expected: InventoryItem[], items: InventoryItem[]): Promise<void> {
    await this.repository.apply(channelId, expected.map(toEditItem), items.map(toEditItem));
  }
  async fetchAll(channelId: string): Promise<InventoryItem[]> { return (await this.repository.fetchAll(channelId)).map(fromStored); }
  async findById(channelId: string, id: string): Promise<InventoryItem | null> {
    const item = await this.repository.findById(channelId, id); return item ? fromStored(item) : null;
  }
  async findByName(channelId: string, name: string): Promise<InventoryItem | null> {
    const item = await this.repository.findByName(channelId, name); return item ? fromStored(item) : null;
  }
  async append(channelId: string, item: Omit<InventoryItem, 'id'>): Promise<OperationResult> {
    await this.repository.append(channelId, { name: item.name, stock: item.stock, category: item.category || null }); return { success: true };
  }
  async update(channelId: string, item: InventoryItem): Promise<OperationResult> {
    await this.repository.update(channelId, toEditItem(item)); return { success: true };
  }
  async bulkUpdate(channelId: string, items: InventoryItem[]): Promise<OperationResult> {
    await this.repository.bulkUpdate(channelId, items.map(toEditItem)); return { success: true };
  }
  async delete(channelId: string, id: string): Promise<OperationResult> {
    await this.repository.delete(channelId, id); return { success: true };
  }
}
