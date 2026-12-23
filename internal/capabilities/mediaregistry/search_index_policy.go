package mediaregistry

// SearchIndexTaxonomySQL is the canonical taxonomy predicate for the derived
// semantic-search projection. It deliberately does not use index_state:
// INDEXED is an observed projection result, while eligibility is a property
// of the canonical asset row and its taxonomy.
const SearchIndexTaxonomySQL = `
    ((media_type = 'video' AND asset_kind IN ('clip','stock_video','generated_video','rendered_video'))
     OR (media_type = 'image' AND asset_kind IN ('stock_image','web_image','ai_image','graphic')))
    AND COALESCE(namespace, '') != ''
    AND COALESCE(source_type, '') != ''
    AND (deleted_at IS NULL OR deleted_at = '')
`

// SearchIndexEligibilitySQL is the complete predicate for assets that can be
// reconstructed into pgvector points.
const SearchIndexEligibilitySQL = SearchIndexTaxonomySQL + `
    AND EXISTS (SELECT 1 FROM media_embeddings e WHERE e.asset_id = media_assets.id AND e.embedding_type = 'text')
`
