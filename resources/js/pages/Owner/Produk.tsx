import HppCalculator from '@/components/catalog/HppCalculator';
import { useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { router, usePage } from '@inertiajs/react';
import type { ResolvedComponent } from '@inertiajs/react';

import OwnerLayout from '@/app/layouts/OwnerLayout';
import ProductFormModal from '@/components/catalog/ProductFormModal';
import type { ProductFormValues } from '@/components/catalog/ProductFormModal';
import ProductTable from '@/components/catalog/ProductTable';
import type { PageProps, ProductStock, RawMaterial, RecipeLine } from '@/shared/lib/types';

type Props = {
    products: ProductStock[];
    recipes: RecipeLine[];
    materials: RawMaterial[];
};

// fieldErrorsFrom turns Inertia's one-message-per-field errors into the list
// shape the product form renders.
function fieldErrorsFrom(errors: Record<string, string>): Record<string, string[]> {
    return Object.fromEntries(Object.entries(errors).map(([field, message]) => [field, [message]]));
}

const Produk: ResolvedComponent = ({ products, materials }: Props) => {
    const canManage = usePage<PageProps>().props.auth?.plan.manage_products === true;
    const [calculator, setCalculator] = useState(false);
    const [estimate, setEstimate] = useState<{ cost: number; price: number }>();
    const [query, setQuery] = useState('');
    const [category, setCategory] = useState('all');
    const [formOpen, setFormOpen] = useState(false);
    const [editing, setEditing] = useState<ProductStock | null>(null);
    const [saving, setSaving] = useState(false);
    const [formError, setFormError] = useState<string | null>(null);
    const [fieldErrors, setFieldErrors] = useState<Record<string, string[]>>({});

    const visibleProducts = useMemo(() => {
        const term = query.toLowerCase().trim();

        return products.filter((product) => {
            const matchesSearch = product.name.toLowerCase().includes(term);
            const matchesCategory = category === 'all' || product.category === category;

            return matchesSearch && matchesCategory;
        });
    }, [products, query, category]);

    function openCreate() {
        setEditing(null);
        setFormError(null);
        setFieldErrors({});
        setFormOpen(true);
    }

    function openEdit(product: ProductStock) {
        setEditing(product);
        setFormError(null);
        setFieldErrors({});
        setFormOpen(true);
    }

    function closeForm() {
        if (saving) {
            return;
        }

        setFormOpen(false);
        setEditing(null);
        setFormError(null);
        setFieldErrors({});
    }

    function saveProduct(values: ProductFormValues) {
        setSaving(true);
        setFormError(null);
        setFieldErrors({});

        const options = {
            preserveScroll: true,
            onSuccess: () => {
                setSaving(false);
                setFormOpen(false);
                setCalculator(false);
                setEstimate(undefined);
                setEditing(null);
            },
            onError: (errors: Record<string, string>) => {
                setSaving(false);
                setFormError('Periksa kembali isian produk.');
                setFieldErrors(fieldErrorsFrom(errors));
            },
        };

        if (editing === null) {
            router.post('/produk', values, options);

            return;
        }

        router.put(`/produk/${editing.id}`, values, options);
    }

    function toggleActive(product: ProductStock) {
        router.put(`/produk/${product.id}`, { is_active: !product.is_active }, { preserveScroll: true });
    }

    function removeProduct(product: ProductStock) {
        router.delete(`/produk/${product.id}`, { preserveScroll: true });
    }

    return (
        <>
            <div
                className="flex flex-wrap gap-2 rounded-xl bg-surface-container-low p-1 w-fit"
                role="group"
                aria-label="Tampilan produk"
            >
                {['Menu', 'Kalkulator HPP'].map((label, i) => (
                    <button
                        key={label}
                        type="button"
                        aria-pressed={calculator === (i === 1)}
                        onClick={() => setCalculator(i === 1)}
                        className={`rounded-lg px-4 py-2 text-sm font-semibold ${calculator === (i === 1) ? 'bg-primary-container text-on-primary' : 'text-on-surface-variant hover:bg-surface-container-high'}`}
                    >
                        {label}
                    </button>
                ))}
            </div>
            <div hidden={!calculator}>
                <HppCalculator
                    materials={materials ?? []}
                    onCreate={
                        canManage
                            ? (cost, price) => {
                                  setEstimate({ cost, price });
                                  openCreate();
                              }
                            : undefined
                    }
                />
            </div>
            <div hidden={calculator}>
                <div className="flex flex-wrap items-center gap-2">
                    <div className="relative flex-1 sm:flex-initial">
                        <span className="material-symbols-outlined text-on-surface-variant text-[18px] absolute left-3 top-1/2 -translate-y-1/2 pointer-events-none">
                            search
                        </span>
                        <input
                            className="w-full sm:w-56 pl-9 pr-3 py-2 bg-surface-container-lowest border border-outline-variant rounded-lg font-body-md text-body-md text-on-surface placeholder:text-on-surface-variant focus:outline-none focus:border-primary-container focus:ring-1 focus:ring-primary-container"
                            placeholder="Cari nama menu..."
                            type="text"
                            value={query}
                            onChange={(event) => setQuery(event.target.value)}
                        />
                    </div>
                    <select
                        aria-label="Filter Kategori"
                        className="py-2 pl-3 pr-8 bg-surface-container-lowest border border-outline-variant rounded-lg font-body-md text-body-md text-on-surface focus:outline-none focus:border-primary-container focus:ring-1 focus:ring-primary-container"
                        value={category}
                        onChange={(event) => setCategory(event.target.value)}
                    >
                        <option value="all">Semua Kategori</option>
                        <option value="Kopi">Kopi</option>
                        <option value="Non-Kopi">Non-Kopi</option>
                    </select>
                    {canManage && (
                        <button
                            className="inline-flex items-center gap-1.5 px-4 py-2 bg-primary-container hover:bg-primary text-on-primary rounded-lg font-label-lg text-label-lg transition-all duration-150 active:scale-95 shadow-sm"
                            type="button"
                            onClick={openCreate}
                        >
                            <span>+ Tambah produk</span>
                        </button>
                    )}
                </div>
            </div>
            {formError !== null && (
                <div
                    className="rounded-lg border border-error/40 bg-error-container px-4 py-2.5 font-body-sm text-body-sm text-on-error-container"
                    role="alert"
                >
                    {formError}
                </div>
            )}
            {!calculator && (
                <ProductTable
                    canManage={canManage}
                    loading={false}
                    products={visibleProducts}
                    onDelete={(product) => removeProduct(product)}
                    onEdit={openEdit}
                    onToggleActive={(product) => toggleActive(product)}
                />
            )}
            {formOpen && (
                <ProductFormModal
                    estimate={calculator ? estimate : undefined}
                    error={formError}
                    fieldErrors={fieldErrors}
                    product={editing}
                    saving={saving}
                    onClose={closeForm}
                    onSubmit={saveProduct}
                />
            )}
        </>
    );
};

Produk.layout = (page: ReactNode) => (
    <OwnerLayout active="produk" section="Produk & HPP" title="Produk">
        {page}
    </OwnerLayout>
);

export default Produk;
