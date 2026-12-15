-- Fold Vietnamese tone marks without requiring the optional unaccent extension.
-- Normalize composed/decomposed Unicode before removing accents from public search.
CREATE FUNCTION catalog_search_fold(value text) RETURNS text
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT translate(translate(
        normalize(lower(value), NFD),
        U&'\0300\0301\0303\0309\0323\0302\0306\031b',
        ''
    ), 'đ', 'd');
$$;
