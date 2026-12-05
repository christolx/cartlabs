package catalog

import (
	"context"
	"fmt"
)

func (r *PostgresRepository) Categories(ctx context.Context) ([]Category, error) {
	rows, err := r.pool.Query(ctx, `SELECT id::text,name,slug FROM categories ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	defer rows.Close()
	items := make([]Category, 0)
	for rows.Next() {
		var item Category
		if err := rows.Scan(&item.ID, &item.Name, &item.Slug); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *PostgresRepository) ListPublic(ctx context.Context, filters Filters) (Page, error) {
	return r.listPublic(ctx, filters, nil, false)
}

func (r *PostgresRepository) ListPublicCandidates(ctx context.Context, filters Filters, candidates []string) (Page, error) {
	return r.listPublic(ctx, filters, candidates, true)
}

func (r *PostgresRepository) listPublic(ctx context.Context, filters Filters, candidates []string, candidateSearch bool) (Page, error) {
	search, category, storeSlug := nullableText(filters.Search), nullableText(filters.CategorySlug), nullableText(filters.StoreSlug)
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*) FROM products p JOIN stores s ON s.id=p.store_id JOIN categories c ON c.id=p.category_id
		JOIN LATERAL (SELECT min(price_minor) min_price,bool_or(stock>0) in_stock FROM product_variants WHERE product_id=p.id AND active) prices ON prices.min_price IS NOT NULL
		WHERE p.status='published' AND s.status='approved'
		AND ((NOT $6::boolean AND ($1::text IS NULL OR p.name ILIKE '%'||$1||'%' OR p.description ILIKE '%'||$1||'%'))
			OR ($6::boolean AND p.id=ANY($7::uuid[])))
		AND ($2::text IS NULL OR c.slug=$2) AND ($3::bigint IS NULL OR prices.min_price >= $3)
		AND ($4::bigint IS NULL OR prices.min_price <= $4) AND (NOT $5 OR prices.in_stock)
		AND ($8::text IS NULL OR s.slug=$8)`,
		search, category, filters.MinPrice, filters.MaxPrice, filters.InStock, candidateSearch, candidates, storeSlug).Scan(&total)
	if err != nil {
		return Page{}, fmt.Errorf("count public products: %w", err)
	}
	rows, err := r.pool.Query(ctx, `
		SELECT p.id::text,p.name,p.slug,s.name,s.slug,c.id::text,c.name,c.slug,prices.min_price,prices.currency,prices.in_stock,
		COALESCE((SELECT url FROM product_images WHERE product_id=p.id ORDER BY position LIMIT 1),'')
		FROM products p JOIN stores s ON s.id=p.store_id JOIN categories c ON c.id=p.category_id
		JOIN LATERAL (SELECT min(price_minor) min_price,min(currency) currency,bool_or(stock>0) in_stock FROM product_variants WHERE product_id=p.id AND active) prices ON prices.min_price IS NOT NULL
		WHERE p.status='published' AND s.status='approved'
		AND ((NOT $6::boolean AND ($1::text IS NULL OR p.name ILIKE '%'||$1||'%' OR p.description ILIKE '%'||$1||'%'))
			OR ($6::boolean AND p.id=ANY($7::uuid[])))
		AND ($2::text IS NULL OR c.slug=$2) AND ($3::bigint IS NULL OR prices.min_price >= $3)
		AND ($4::bigint IS NULL OR prices.min_price <= $4) AND (NOT $5 OR prices.in_stock)
		AND ($8::text IS NULL OR s.slug=$8)
		ORDER BY p.updated_at DESC,p.id DESC LIMIT $9 OFFSET $10`,
		search, category, filters.MinPrice, filters.MaxPrice, filters.InStock, candidateSearch, candidates, storeSlug, filters.PageSize, (filters.Page-1)*filters.PageSize)
	if err != nil {
		return Page{}, fmt.Errorf("list public products: %w", err)
	}
	defer rows.Close()
	items := make([]Summary, 0)
	for rows.Next() {
		var item Summary
		if err := rows.Scan(&item.ID, &item.Name, &item.Slug, &item.StoreName, &item.StoreSlug, &item.Category.ID, &item.Category.Name, &item.Category.Slug,
			&item.MinPriceMinor, &item.Currency, &item.InStock, &item.ImageURL); err != nil {
			return Page{}, fmt.Errorf("scan product summary: %w", err)
		}
		items = append(items, item)
	}
	return Page{Items: items, Page: filters.Page, PageSize: filters.PageSize, Total: total}, rows.Err()
}

func (r *PostgresRepository) FindPublic(ctx context.Context, slug string) (Product, error) {
	value, err := scanProduct(r.pool.QueryRow(ctx, `SELECT `+productSelect+` FROM products p JOIN stores s ON s.id=p.store_id JOIN categories c ON c.id=p.category_id WHERE p.slug=$1 AND p.status='published' AND s.status='approved'`, slug))
	if err != nil {
		return Product{}, err
	}
	return r.loadDetails(ctx, value)
}
